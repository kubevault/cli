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

type GeneratorInterface interface {
	Generate() (string, error)
	GetVaultServerURL() (string, error)
	GetVaultRoleName() (string, error)
}

type SecretObject struct {
	ObjectName string         `json:"objectName,omitempty"`
	SecretPath string         `json:"secretPath,omitempty"`
	SecretKey  string         `json:"secretKey,omitempty"`
	Method     string         `json:"method,omitempty"`
	SecretArgs map[string]any `json:"secretArgs,omitempty"`
}

type Options struct {
	SecretArgs map[string]string
}

type Option func(*Options)

func WithSecretArgs(args map[string]string) Option {
	return func(o *Options) {
		o.SecretArgs = args
	}
}
