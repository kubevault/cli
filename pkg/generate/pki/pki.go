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

package pki

import (
	"context"
	"fmt"

	engineapi "kubevault.dev/apimachinery/apis/engine/v1alpha1"
	"kubevault.dev/cli/pkg/generate/api"

	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/kubernetes"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

var available = map[string]bool{
	"certificate":      true,
	"issuing_ca":       true,
	"ca_chain":         true,
	"private_key":      true,
	"private_key_type": true,
	"serial_number":    true,
	"expiration":       true,
}

type SecretObject = api.SecretObject

type PKIGenerator struct {
	*api.BaseGenerator
	secretArgs map[string]string
}

var _ api.GeneratorInterface = &PKIGenerator{}

func NewPKIGenerator(role []string, srb *engineapi.SecretRoleBinding, keys map[string]string, kc client.Client, kubeClient kubernetes.Interface, secretArgs map[string]string) (*PKIGenerator, error) {
	ctx := context.TODO()

	pkiRole := &engineapi.PKIRole{}
	if err := kc.Get(ctx, types.NamespacedName{Namespace: srb.Namespace, Name: role[1]}, pkiRole); err != nil {
		return nil, err
	}

	base, err := api.NewBaseGenerator(ctx, role, srb, pkiRole.Spec.SecretEngineRef.Name, keys, kc, kubeClient)
	if err != nil {
		return nil, err
	}

	return &PKIGenerator{
		BaseGenerator: base,
		secretArgs:    secretArgs,
	}, nil
}

func (g *PKIGenerator) Generate() (string, error) {
	pkiRole := &engineapi.PKIRole{}
	if err := g.KC.Get(context.TODO(), types.NamespacedName{Namespace: g.SRB.Namespace, Name: g.Role[1]}, pkiRole); err != nil {
		return "", err
	}

	return g.MarshalObjects(available, func(key, mapping string) *SecretObject {
		return g.GetSecretObject(key, mapping, pkiRole)
	})
}

func (g *PKIGenerator) GetSecretObject(key, mapping string, pkiRole *engineapi.PKIRole) *SecretObject {
	sePath := g.SecretEnginePath()
	roleName := g.RoleName(pkiRole.Namespace, pkiRole.Name)
	path := fmt.Sprintf("/%s/issue/%s", sePath, roleName)

	var secretArgs map[string]any
	if len(g.secretArgs) > 0 {
		secretArgs = make(map[string]any, len(g.secretArgs))
		for k, v := range g.secretArgs {
			secretArgs[k] = v
		}
	}

	return &SecretObject{
		ObjectName: mapping,
		SecretPath: path,
		SecretKey:  key,
		Method:     "PUT",
		SecretArgs: secretArgs,
	}
}
