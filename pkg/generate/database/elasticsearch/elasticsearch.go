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

package elasticsearch

import (
	engineapi "kubevault.dev/apimachinery/apis/engine/v1alpha1"
	"kubevault.dev/cli/pkg/generate/api"
	"kubevault.dev/cli/pkg/generate/database"

	"k8s.io/client-go/kubernetes"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

type SecretObject = api.SecretObject

type ElasticsearchGenerator struct {
	*database.DatabaseGenerator
}

var _ api.GeneratorInterface = &ElasticsearchGenerator{}

func NewElasticsearchGenerator(role []string, srb *engineapi.SecretRoleBinding, keys map[string]string, kc client.Client, kubeClient *kubernetes.Clientset) (*ElasticsearchGenerator, error) {
	gen, err := database.NewDatabaseGenerator(role, srb, keys, kc, kubeClient)
	if err != nil {
		return nil, err
	}
	return &ElasticsearchGenerator{DatabaseGenerator: gen}, nil
}

func (g *ElasticsearchGenerator) GetSecretObject(key, mapping string, esRole *engineapi.ElasticsearchRole) *SecretObject {
	return g.DatabaseGenerator.GetSecretObject(key, mapping, esRole)
}
