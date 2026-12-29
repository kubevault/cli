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

package azure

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
	"client_id":     true,
	"client_secret": true,
}

type SecretObject = api.SecretObject

type AzureGenerator struct {
	*api.BaseGenerator
}

var _ api.GeneratorInterface = &AzureGenerator{}

func NewAzureGenerator(role []string, srb *engineapi.SecretRoleBinding, keys map[string]string, kc client.Client, kubeClient kubernetes.Interface) (*AzureGenerator, error) {
	ctx := context.TODO()

	azureRole := &engineapi.AzureRole{}
	if err := kc.Get(ctx, types.NamespacedName{Namespace: srb.Namespace, Name: role[1]}, azureRole); err != nil {
		return nil, err
	}

	base, err := api.NewBaseGenerator(ctx, role, srb, azureRole.Spec.SecretEngineRef.Name, keys, kc, kubeClient)
	if err != nil {
		return nil, err
	}

	return &AzureGenerator{
		BaseGenerator: base,
	}, nil
}

func (g *AzureGenerator) Generate() (string, error) {
	azureRole := &engineapi.AzureRole{}
	if err := g.KC.Get(context.TODO(), types.NamespacedName{Namespace: g.SRB.Namespace, Name: g.Role[1]}, azureRole); err != nil {
		return "", err
	}

	return g.MarshalObjects(available, func(key, mapping string) *SecretObject {
		return g.GetSecretObject(key, mapping, azureRole)
	})
}

func (g *AzureGenerator) GetSecretObject(key, mapping string, azureRole *engineapi.AzureRole) *SecretObject {
	sePath := g.SecretEnginePath()
	roleName := g.RoleName(azureRole.Namespace, azureRole.Name)
	path := fmt.Sprintf("%s/creds/%s", sePath, roleName)

	return &SecretObject{
		ObjectName: mapping,
		SecretPath: path,
		SecretKey:  key,
	}
}
