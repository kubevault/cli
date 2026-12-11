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

package database

import (
	"context"
	"fmt"

	engineapi "kubevault.dev/apimachinery/apis/engine/v1alpha1"
	"kubevault.dev/cli/pkg/generate/api"

	"github.com/go-errors/errors"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/kubernetes"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

var available = map[string]bool{
	"username": true,
	"password": true,
}

type roleSpec struct {
	newObject       func() client.Object
	secretEngineRef func(client.Object) string
}

var databaseRoles = map[string]roleSpec{
	engineapi.ResourceKindDruidRole: {
		newObject:       func() client.Object { return &engineapi.DruidRole{} },
		secretEngineRef: func(o client.Object) string { return o.(*engineapi.DruidRole).Spec.SecretEngineRef.Name },
	},
	engineapi.ResourceKindElasticsearchRole: {
		newObject:       func() client.Object { return &engineapi.ElasticsearchRole{} },
		secretEngineRef: func(o client.Object) string { return o.(*engineapi.ElasticsearchRole).Spec.SecretEngineRef.Name },
	},
	engineapi.ResourceKindEtcdRole: {
		newObject:       func() client.Object { return &engineapi.EtcdRole{} },
		secretEngineRef: func(o client.Object) string { return o.(*engineapi.EtcdRole).Spec.SecretEngineRef.Name },
	},
	engineapi.ResourceKindHanaDBRole: {
		newObject:       func() client.Object { return &engineapi.HanaDBRole{} },
		secretEngineRef: func(o client.Object) string { return o.(*engineapi.HanaDBRole).Spec.SecretEngineRef.Name },
	},
	engineapi.ResourceKindIgniteRole: {
		newObject:       func() client.Object { return &engineapi.IgniteRole{} },
		secretEngineRef: func(o client.Object) string { return o.(*engineapi.IgniteRole).Spec.SecretEngineRef.Name },
	},
	engineapi.ResourceKindKafkaRole: {
		newObject:       func() client.Object { return &engineapi.KafkaRole{} },
		secretEngineRef: func(o client.Object) string { return o.(*engineapi.KafkaRole).Spec.SecretEngineRef.Name },
	},
	engineapi.ResourceKindMariaDBRole: {
		newObject:       func() client.Object { return &engineapi.MariaDBRole{} },
		secretEngineRef: func(o client.Object) string { return o.(*engineapi.MariaDBRole).Spec.SecretEngineRef.Name },
	},
	engineapi.ResourceKindMilvusRole: {
		newObject:       func() client.Object { return &engineapi.MilvusRole{} },
		secretEngineRef: func(o client.Object) string { return o.(*engineapi.MilvusRole).Spec.SecretEngineRef.Name },
	},
	engineapi.ResourceKindMongoDBRole: {
		newObject:       func() client.Object { return &engineapi.MongoDBRole{} },
		secretEngineRef: func(o client.Object) string { return o.(*engineapi.MongoDBRole).Spec.SecretEngineRef.Name },
	},
	engineapi.ResourceKindMSSQLServerRole: {
		newObject:       func() client.Object { return &engineapi.MSSQLServerRole{} },
		secretEngineRef: func(o client.Object) string { return o.(*engineapi.MSSQLServerRole).Spec.SecretEngineRef.Name },
	},
	engineapi.ResourceKindMySQLRole: {
		newObject:       func() client.Object { return &engineapi.MySQLRole{} },
		secretEngineRef: func(o client.Object) string { return o.(*engineapi.MySQLRole).Spec.SecretEngineRef.Name },
	},
	engineapi.ResourceKindNeo4jRole: {
		newObject:       func() client.Object { return &engineapi.Neo4jRole{} },
		secretEngineRef: func(o client.Object) string { return o.(*engineapi.Neo4jRole).Spec.SecretEngineRef.Name },
	},
	engineapi.ResourceKindOracleRole: {
		newObject:       func() client.Object { return &engineapi.OracleRole{} },
		secretEngineRef: func(o client.Object) string { return o.(*engineapi.OracleRole).Spec.SecretEngineRef.Name },
	},
	engineapi.ResourceKindPostgresRole: {
		newObject:       func() client.Object { return &engineapi.PostgresRole{} },
		secretEngineRef: func(o client.Object) string { return o.(*engineapi.PostgresRole).Spec.SecretEngineRef.Name },
	},
	engineapi.ResourceKindQdrantRole: {
		newObject:       func() client.Object { return &engineapi.QdrantRole{} },
		secretEngineRef: func(o client.Object) string { return o.(*engineapi.QdrantRole).Spec.SecretEngineRef.Name },
	},
	engineapi.ResourceKindRabbitMQRole: {
		newObject:       func() client.Object { return &engineapi.RabbitMQRole{} },
		secretEngineRef: func(o client.Object) string { return o.(*engineapi.RabbitMQRole).Spec.SecretEngineRef.Name },
	},
	engineapi.ResourceKindRedisRole: {
		newObject:       func() client.Object { return &engineapi.RedisRole{} },
		secretEngineRef: func(o client.Object) string { return o.(*engineapi.RedisRole).Spec.SecretEngineRef.Name },
	},
	engineapi.ResourceKindSolrRole: {
		newObject:       func() client.Object { return &engineapi.SolrRole{} },
		secretEngineRef: func(o client.Object) string { return o.(*engineapi.SolrRole).Spec.SecretEngineRef.Name },
	},
	engineapi.ResourceKindWeaviateRole: {
		newObject:       func() client.Object { return &engineapi.WeaviateRole{} },
		secretEngineRef: func(o client.Object) string { return o.(*engineapi.WeaviateRole).Spec.SecretEngineRef.Name },
	},
}

func IsSupportedRole(kind string) bool {
	_, ok := databaseRoles[kind]
	return ok
}

type DatabaseGenerator struct {
	*api.BaseGenerator
	spec    roleSpec
	roleObj client.Object
}

var _ api.GeneratorInterface = &DatabaseGenerator{}

func NewDatabaseGenerator(role []string, srb *engineapi.SecretRoleBinding, keys map[string]string, kc client.Client, kubeClient kubernetes.Interface) (*DatabaseGenerator, error) {
	spec, ok := databaseRoles[role[0]]
	if !ok {
		return nil, errors.Errorf("unknown database role %s", role[0])
	}

	ctx := context.TODO()
	roleObj := spec.newObject()
	if err := kc.Get(ctx, types.NamespacedName{Namespace: srb.Namespace, Name: role[1]}, roleObj); err != nil {
		return nil, err
	}

	base, err := api.NewBaseGenerator(ctx, role, srb, spec.secretEngineRef(roleObj), keys, kc, kubeClient)
	if err != nil {
		return nil, err
	}

	return &DatabaseGenerator{
		BaseGenerator: base,
		spec:          spec,
		roleObj:       roleObj,
	}, nil
}

func (g *DatabaseGenerator) Generate() (string, error) {
	roleObj := g.spec.newObject()
	if err := g.KC.Get(context.TODO(), types.NamespacedName{Namespace: g.SRB.Namespace, Name: g.Role[1]}, roleObj); err != nil {
		return "", err
	}

	return g.MarshalObjects(available, func(key, mapping string) *api.SecretObject {
		return g.GetSecretObject(key, mapping, roleObj)
	})
}

func (g *DatabaseGenerator) GetSecretObject(key, mapping string, roleObj client.Object) *api.SecretObject {
	sePath := g.SecretEnginePath()
	roleName := g.RoleName(roleObj.GetNamespace(), roleObj.GetName())
	path := fmt.Sprintf("/%s/creds/%s", sePath, roleName)

	return &api.SecretObject{
		ObjectName: mapping,
		SecretPath: path,
		SecretKey:  key,
	}
}
