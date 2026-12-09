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

// Package keyprefix finds the prefix under which the unsealer stored a VaultServer's root token and
// unseal keys.
package keyprefix

import (
	"context"

	"kubevault.dev/cli/pkg/token-keys-store/workload"

	"k8s.io/client-go/kubernetes"
)

// Of returns the --key-prefix argument of the unsealer container of the VaultServer's workload, which
// for a distributed VaultServer is named k8s.<cluster-uid>.<namespace>.<name>. It is empty when the
// workload names none.
func Of(ctx context.Context, kc kubernetes.Interface, namespace, name string) (string, error) {
	u, err := workload.GetUnsealer(ctx, kc, namespace, name)
	if err != nil {
		return "", err
	}
	return u.Arg("--key-prefix="), nil
}
