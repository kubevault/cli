/*
Copyright AppsCode Inc. and Contributors

Licensed under the AppsCode Community License 1.0.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    https://github.com/appscode/licenses/raw/1.0.0/AppsCode-Community-1.0.0.md

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package gcp

import (
	"context"
	"fmt"
	"strings"

	engineapi "kubevault.dev/apimachinery/apis/engine/v1alpha1"
	vaultv1a2 "kubevault.dev/apimachinery/apis/kubevault/v1alpha2"
	policyapi "kubevault.dev/apimachinery/apis/policy/v1alpha1"
	"kubevault.dev/cli/pkg/generate/api"
	"kubevault.dev/cli/pkg/token-keys-store/workload"

	"github.com/go-errors/errors"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/kubernetes"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/yaml"
)

var available = map[string]bool{
	"token":            true,
	"private_key_data": true,
	"key_type":         true,
	"key_algorithm":    true,
}

type SecretObject struct {
	ObjectName string         `json:"objectName,omitempty"`
	SecretPath string         `json:"secretPath,omitempty"`
	SecretKey  string         `json:"secretKey,omitempty"`
	Method     string         `json:"method,omitempty"`
	SecretArgs map[string]any `json:"secretArgs,omitempty"`
}

type GCPGenerator struct {
	role        []string
	srb         *engineapi.SecretRoleBinding
	se          *engineapi.SecretEngine
	keys        map[string]string
	kc          client.Client
	clusterName string
	distributed bool
	kubeClient  *kubernetes.Clientset
}

var _ api.GeneratorInterface = &GCPGenerator{}

func NewGCPGenerator(role []string, srb *engineapi.SecretRoleBinding, keys map[string]string, kc client.Client, kubeClient *kubernetes.Clientset) (*GCPGenerator, error) {
	ctx := context.TODO()

	gcpRole := &engineapi.GCPRole{}
	if err := kc.Get(ctx, types.NamespacedName{Namespace: srb.Namespace, Name: role[1]}, gcpRole); err != nil {
		return nil, err
	}

	se := &engineapi.SecretEngine{}
	if err := kc.Get(ctx, types.NamespacedName{Namespace: srb.Namespace, Name: gcpRole.Spec.SecretEngineRef.Name}, se); err != nil {
		return nil, err
	}

	u, err := workload.GetUnsealer(ctx, kubeClient, se.Spec.VaultRef.Namespace, se.Spec.VaultRef.Name)
	if err != nil {
		return nil, err
	}

	return &GCPGenerator{
		role:        role,
		srb:         srb,
		se:          se,
		keys:        keys,
		kc:          kc,
		clusterName: u.Arg("--cluster-name="),
		distributed: u.Distributed,
		kubeClient:  kubeClient,
	}, nil
}

func (g *GCPGenerator) Generate() (string, error) {
	gcpRole := &engineapi.GCPRole{}
	if err := g.kc.Get(context.TODO(), types.NamespacedName{Namespace: g.srb.Namespace, Name: g.role[1]}, gcpRole); err != nil {
		return "", err
	}

	for key := range g.keys {
		if _, ok := available[key]; !ok {
			var klist []string
			for k := range available {
				klist = append(klist, k)
			}
			return "", errors.Errorf("key %s not available for roleKind %s\navailable keys are: %s", key, g.role[0], strings.Join(klist, ", "))
		}
	}

	var object []SecretObject
	for key, mapping := range g.keys {
		doc := g.GetSecretObject(key, mapping, gcpRole)
		object = append(object, *doc)
	}

	data, err := yaml.Marshal(object)
	if err != nil {
		return "", err
	}

	return string(data), nil
}

func (g *GCPGenerator) GetVaultServerURL() (string, error) {
	if g.distributed {
		return workload.AppBindingURL(context.TODO(), g.kubeClient, g.se.Spec.VaultRef.Namespace, g.se.Spec.VaultRef.Name)
	}

	vs := &vaultv1a2.VaultServer{}
	if err := g.kc.Get(context.TODO(), types.NamespacedName{Namespace: g.se.Spec.VaultRef.Namespace, Name: g.se.Spec.VaultRef.Name}, vs); err != nil {
		return "", err
	}

	address := fmt.Sprintf("%s://%s.%s:8200", vs.Scheme(), vs.Name, vs.Namespace)
	return address, nil
}

func (g *GCPGenerator) GetVaultRoleName() (string, error) {
	vpb := &policyapi.VaultPolicyBinding{}
	if err := g.kc.Get(context.TODO(), types.NamespacedName{Namespace: g.se.Spec.VaultRef.Namespace, Name: g.srb.VaultPolicyBindingName()}, vpb); err != nil {
		return "", err
	}

	return vpb.Spec.VaultRoleName, nil
}

func (g *GCPGenerator) GetSecretObject(key, mapping string, gcpRole *engineapi.GCPRole) *SecretObject {
	var path string
	sePath := fmt.Sprintf("k8s.%s.%s.%s.%s", g.clusterName, g.se.GetSecretEngineType(), g.se.Namespace, g.se.Name)
	roleName := fmt.Sprintf("k8s.%s.%s.%s", g.clusterName, gcpRole.Namespace, gcpRole.Name)

	if gcpRole.Spec.SecretType == engineapi.GCPSecretServiceAccountKey {
		path = fmt.Sprintf("/%s/roleset/%s/key", sePath, roleName)
	} else {
		path = fmt.Sprintf("/%s/roleset/%s/token", sePath, roleName)
	}

	return &SecretObject{
		ObjectName: mapping,
		SecretPath: path,
		SecretKey:  key,
	}
}
