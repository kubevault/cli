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

// Package workload finds the workload of a VaultServer: its StatefulSet or, for a distributed
// VaultServer, its CattleSet.
package workload

import (
	"context"
	"encoding/json"
	"strings"

	vaultv1a2 "kubevault.dev/apimachinery/apis/kubevault/v1alpha2"

	"github.com/pkg/errors"
	core "k8s.io/api/core/v1"
	kerr "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

// Unsealer is the unsealer container of a VaultServer's workload.
type Unsealer struct {
	// Distributed is true when the workload is a CattleSet running in the Member clusters.
	Distributed bool
	Args        []string
}

// Arg returns the value of the unsealer's --flag=value argument, or "" when it has none. The flag is
// given with its dashes and trailing "=", e.g. "--cluster-name=".
func (u *Unsealer) Arg(flag string) string {
	for _, arg := range u.Args {
		if v, ok := strings.CutPrefix(arg, flag); ok {
			return v
		}
	}
	return ""
}

// GetUnsealer reads the unsealer container of the VaultServer's StatefulSet, or, when there is none, of
// its CattleSet. A distributed VaultServer has no StatefulSet: its pods are a CattleSet's, running in
// the Member clusters. The CattleSet is read as raw JSON so the CLI needs neither its API types nor a
// dynamic client.
func GetUnsealer(ctx context.Context, kc kubernetes.Interface, namespace, name string) (*Unsealer, error) {
	sts, err := kc.AppsV1().StatefulSets(namespace).Get(ctx, name, metav1.GetOptions{})
	switch {
	case err == nil:
		return &Unsealer{Args: unsealerArgs(sts.Spec.Template.Spec.Containers)}, nil
	case !kerr.IsNotFound(err):
		return nil, err
	}

	var cs struct {
		Spec struct {
			Template core.PodTemplateSpec `json:"template"`
		} `json:"spec"`
	}
	if err := getRaw(ctx, kc, "/apis/apps.k8s.appscode.com/v1/namespaces/"+namespace+"/cattlesets/"+name, &cs); err != nil {
		if kerr.IsNotFound(err) {
			return nil, errors.Errorf("neither StatefulSet nor CattleSet %s/%s found", namespace, name)
		}
		return nil, errors.Wrapf(err, "failed to read CattleSet %s/%s", namespace, name)
	}
	return &Unsealer{Distributed: true, Args: unsealerArgs(cs.Spec.Template.Spec.Containers)}, nil
}

// AppBindingURL returns the Vault URL the VaultServer's AppBinding publishes. For a distributed
// VaultServer that is its slice name, which resolves only inside the slice network.
func AppBindingURL(ctx context.Context, kc kubernetes.Interface, namespace, name string) (string, error) {
	var ab struct {
		Spec struct {
			ClientConfig struct {
				URL string `json:"url"`
			} `json:"clientConfig"`
		} `json:"spec"`
	}
	if err := getRaw(ctx, kc, "/apis/appcatalog.appscode.com/v1alpha1/namespaces/"+namespace+"/appbindings/"+name, &ab); err != nil {
		return "", errors.Wrapf(err, "failed to read AppBinding %s/%s", namespace, name)
	}
	if ab.Spec.ClientConfig.URL == "" {
		return "", errors.Errorf("AppBinding %s/%s publishes no URL", namespace, name)
	}
	return ab.Spec.ClientConfig.URL, nil
}

func getRaw(ctx context.Context, kc kubernetes.Interface, path string, into any) error {
	raw, err := kc.CoreV1().RESTClient().Get().AbsPath(path).DoRaw(ctx)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, into)
}

func unsealerArgs(containers []core.Container) []string {
	for _, c := range containers {
		if c.Name == vaultv1a2.VaultUnsealerContainerName {
			return c.Args
		}
	}
	return nil
}
