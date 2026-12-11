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

package generate

import (
	engineapi "kubevault.dev/apimachinery/apis/engine/v1alpha1"
	"kubevault.dev/cli/pkg/generate/api"
	"kubevault.dev/cli/pkg/generate/aws"
	"kubevault.dev/cli/pkg/generate/azure"
	"kubevault.dev/cli/pkg/generate/database"
	"kubevault.dev/cli/pkg/generate/gcp"
	"kubevault.dev/cli/pkg/generate/pki"

	"github.com/go-errors/errors"
	"k8s.io/client-go/kubernetes"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

func NewGenerator(role []string, srb *engineapi.SecretRoleBinding, keys map[string]string, kc client.Client, kubeClient kubernetes.Interface, opts ...api.Option) (api.GeneratorInterface, error) {
	var o api.Options
	for _, opt := range opts {
		if opt != nil {
			opt(&o)
		}
	}

	switch role[0] {
	case engineapi.ResourceKindGCPRole:
		return gcp.NewGCPGenerator(role, srb, keys, kc, kubeClient)
	case engineapi.ResourceKindAWSRole:
		return aws.NewAWSGenerator(role, srb, keys, kc, kubeClient)
	case engineapi.ResourceKindAzureRole:
		return azure.NewAzureGenerator(role, srb, keys, kc, kubeClient)
	case engineapi.ResourceKindPKIRole:
		return pki.NewPKIGenerator(role, srb, keys, kc, kubeClient, o.SecretArgs)
	default:
		if database.IsSupportedRole(role[0]) {
			return database.NewDatabaseGenerator(role, srb, keys, kc, kubeClient)
		}
		return nil, errors.New("unknown role")
	}
}
