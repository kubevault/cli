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
	"encoding/json"
	"strings"

	vaultv1a2 "kubevault.dev/apimachinery/apis/kubevault/v1alpha2"

	"github.com/pkg/errors"
	core "k8s.io/api/core/v1"
	kerr "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

const keyPrefixArg = "--key-prefix="

// Of returns the --key-prefix argument of the unsealer container of the VaultServer's workload: its
// StatefulSet, or, when there is none, its CattleSet. A distributed VaultServer has no StatefulSet: its
// pods are a CattleSet's, running in the Member clusters, and the keys are named
// k8s.<cluster-uid>.<namespace>.<name>-... after it. The CattleSet is read as raw JSON so the CLI needs
// neither its API types nor a dynamic client. The prefix is empty when the workload names none.
func Of(ctx context.Context, kc kubernetes.Interface, namespace, name string) (string, error) {
	sts, err := kc.AppsV1().StatefulSets(namespace).Get(ctx, name, metav1.GetOptions{})
	switch {
	case err == nil:
		return fromContainers(sts.Spec.Template.Spec.Containers), nil
	case !kerr.IsNotFound(err):
		return "", err
	}

	raw, err := kc.CoreV1().RESTClient().Get().
		AbsPath("/apis/apps.k8s.appscode.com/v1/namespaces/" + namespace + "/cattlesets/" + name).
		DoRaw(ctx)
	if err != nil {
		if kerr.IsNotFound(err) {
			return "", errors.Errorf("neither StatefulSet nor CattleSet %s/%s found", namespace, name)
		}
		return "", err
	}
	var cs struct {
		Spec struct {
			Template core.PodTemplateSpec `json:"template"`
		} `json:"spec"`
	}
	if err := json.Unmarshal(raw, &cs); err != nil {
		return "", errors.Wrapf(err, "failed to read CattleSet %s/%s", namespace, name)
	}
	return fromContainers(cs.Spec.Template.Spec.Containers), nil
}

func fromContainers(containers []core.Container) string {
	for _, c := range containers {
		if c.Name != vaultv1a2.VaultUnsealerContainerName {
			continue
		}
		for _, arg := range c.Args {
			if p, ok := strings.CutPrefix(arg, keyPrefixArg); ok {
				return p
			}
		}
	}
	return ""
}
