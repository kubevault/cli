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

package api

import (
	"context"
	"fmt"
	"sort"
	"strings"

	engineapi "kubevault.dev/apimachinery/apis/engine/v1alpha1"
	vaultv1a2 "kubevault.dev/apimachinery/apis/kubevault/v1alpha2"
	policyapi "kubevault.dev/apimachinery/apis/policy/v1alpha1"
	"kubevault.dev/cli/pkg/token-keys-store/workload"

	"github.com/go-errors/errors"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/kubernetes"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/yaml"
)

type BaseGenerator struct {
	Role        []string
	SRB         *engineapi.SecretRoleBinding
	SE          *engineapi.SecretEngine
	Keys        map[string]string
	KC          client.Client
	KubeClient  kubernetes.Interface
	ClusterName string
	Distributed bool
}

func NewBaseGenerator(
	ctx context.Context,
	role []string,
	srb *engineapi.SecretRoleBinding,
	seName string,
	keys map[string]string,
	kc client.Client,
	kubeClient kubernetes.Interface,
) (*BaseGenerator, error) {
	se := &engineapi.SecretEngine{}
	if err := kc.Get(ctx, types.NamespacedName{Namespace: srb.Namespace, Name: seName}, se); err != nil {
		return nil, err
	}

	u, err := workload.GetUnsealer(ctx, kubeClient, se.Spec.VaultRef.Namespace, se.Spec.VaultRef.Name)
	if err != nil {
		return nil, err
	}

	return &BaseGenerator{
		Role:        role,
		SRB:         srb,
		SE:          se,
		Keys:        keys,
		KC:          kc,
		KubeClient:  kubeClient,
		ClusterName: u.Arg("--cluster-name="),
		Distributed: u.Distributed,
	}, nil
}

func (b *BaseGenerator) clusterOrDash() string {
	if b.ClusterName != "" {
		return b.ClusterName
	}
	return "-"
}

// SecretEnginePath returns the Vault mount path for the SecretEngine.
// When Status.Path is set by the operator (e.g. local or spoke-prefixed remote
// mounts), it is used verbatim; otherwise it falls back to the standard
// k8s.<cluster>.<type>.<ns>.<name> layout.
func (b *BaseGenerator) SecretEnginePath() string {
	if b.SE.Status.Path != "" {
		return b.SE.Status.Path
	}
	return fmt.Sprintf("k8s.%s.%s.%s.%s", b.clusterOrDash(), b.SE.GetSecretEngineType(), b.SE.Namespace, b.SE.Name)
}

func (b *BaseGenerator) RoleName(namespace, name string) string {
	return fmt.Sprintf("k8s.%s.%s.%s", b.clusterOrDash(), namespace, name)
}

func (b *BaseGenerator) GetVaultServerURL() (string, error) {
	if b.Distributed {
		return workload.AppBindingURL(context.TODO(), b.KubeClient, b.SE.Spec.VaultRef.Namespace, b.SE.Spec.VaultRef.Name)
	}

	vs := &vaultv1a2.VaultServer{}
	if err := b.KC.Get(context.TODO(), types.NamespacedName{Namespace: b.SE.Spec.VaultRef.Namespace, Name: b.SE.Spec.VaultRef.Name}, vs); err != nil {
		return "", err
	}

	return fmt.Sprintf("%s://%s.%s:8200", vs.Scheme(), vs.Name, vs.Namespace), nil
}

func (b *BaseGenerator) GetVaultRoleName() (string, error) {
	vpb := &policyapi.VaultPolicyBinding{}
	if err := b.KC.Get(context.TODO(), types.NamespacedName{Namespace: b.SE.Spec.VaultRef.Namespace, Name: b.SRB.VaultPolicyBindingName()}, vpb); err != nil {
		return "", err
	}

	return vpb.Spec.VaultRoleName, nil
}

func (b *BaseGenerator) ValidateKeys(available map[string]bool) error {
	for key := range b.Keys {
		if _, ok := available[key]; !ok {
			klist := make([]string, 0, len(available))
			for k := range available {
				klist = append(klist, k)
			}
			sort.Strings(klist)
			return errors.Errorf("key %s not available for roleKind %s\navailable keys are: %s", key, b.Role[0], strings.Join(klist, ", "))
		}
	}
	return nil
}

func (b *BaseGenerator) MarshalObjects(available map[string]bool, build func(key, mapping string) *SecretObject) (string, error) {
	if err := b.ValidateKeys(available); err != nil {
		return "", err
	}

	keys := make([]string, 0, len(b.Keys))
	for key := range b.Keys {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	objects := make([]SecretObject, 0, len(keys))
	for _, key := range keys {
		doc := build(key, b.Keys[key])
		objects = append(objects, *doc)
	}

	data, err := yaml.Marshal(objects)
	if err != nil {
		return "", err
	}

	return string(data), nil
}
