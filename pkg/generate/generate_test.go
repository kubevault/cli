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
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	engineapi "kubevault.dev/apimachinery/apis/engine/v1alpha1"
	vaultv1a2 "kubevault.dev/apimachinery/apis/kubevault/v1alpha2"
	policyapi "kubevault.dev/apimachinery/apis/policy/v1alpha1"
	"kubevault.dev/cli/pkg/generate/api"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	kerr "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/yaml"
)

type memClient struct {
	client.Client
	objects map[string]client.Object
}

func objectKey(t reflect.Type, ns, name string) string {
	if t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	return t.Name() + "/" + ns + "/" + name
}

func newMemClient(objs ...client.Object) *memClient {
	m := &memClient{objects: make(map[string]client.Object, len(objs))}
	for _, o := range objs {
		m.objects[objectKey(reflect.TypeOf(o), o.GetNamespace(), o.GetName())] = o
	}
	return m
}

func (m *memClient) Get(_ context.Context, key client.ObjectKey, obj client.Object, _ ...client.GetOption) error {
	stored, ok := m.objects[objectKey(reflect.TypeOf(obj), key.Namespace, key.Name)]
	if !ok {
		return kerr.NewNotFound(schema.GroupResource{Resource: reflect.TypeOf(obj).Elem().Name()}, key.Name)
	}
	raw, err := json.Marshal(stored)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, obj)
}

const (
	testVaultNS   = "vault-ns"
	testVaultName = "vault"
)

func newTestKubeClient(t *testing.T, distributed bool, clusterName, appURL string) *kubernetes.Clientset {
	t.Helper()

	podSpec := corev1.PodSpec{
		Containers: []corev1.Container{
			{
				Name: vaultv1a2.VaultUnsealerContainerName,
				Args: []string{
					"--cluster-name=" + clusterName,
					"--key-prefix=k8s.uid." + testVaultNS + "." + testVaultName,
				},
			},
		},
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/apis/apps/v1/namespaces/" + testVaultNS + "/statefulsets/" + testVaultName:
			if distributed {
				w.WriteHeader(http.StatusNotFound)
				_ = json.NewEncoder(w).Encode(kerr.NewNotFound(schema.GroupResource{Group: "apps", Resource: "statefulsets"}, testVaultName).Status())
				return
			}
			sts := appsv1.StatefulSet{
				TypeMeta:   metav1.TypeMeta{APIVersion: "apps/v1", Kind: "StatefulSet"},
				ObjectMeta: metav1.ObjectMeta{Namespace: testVaultNS, Name: testVaultName},
				Spec: appsv1.StatefulSetSpec{
					Template: corev1.PodTemplateSpec{Spec: podSpec},
				},
			}
			_ = json.NewEncoder(w).Encode(sts)
		case "/apis/apps.k8s.appscode.com/v1/namespaces/" + testVaultNS + "/cattlesets/" + testVaultName:
			if !distributed {
				w.WriteHeader(http.StatusNotFound)
				_ = json.NewEncoder(w).Encode(kerr.NewNotFound(schema.GroupResource{Group: "apps.k8s.appscode.com", Resource: "cattlesets"}, testVaultName).Status())
				return
			}
			cs := map[string]any{
				"apiVersion": "apps.k8s.appscode.com/v1",
				"kind":       "CattleSet",
				"metadata":   map[string]any{"namespace": testVaultNS, "name": testVaultName},
				"spec": map[string]any{
					"template": map[string]any{"spec": podSpec},
				},
			}
			_ = json.NewEncoder(w).Encode(cs)
		case "/apis/appcatalog.appscode.com/v1alpha1/namespaces/" + testVaultNS + "/appbindings/" + testVaultName:
			ab := map[string]any{
				"apiVersion": "appcatalog.appscode.com/v1alpha1",
				"kind":       "AppBinding",
				"metadata":   map[string]any{"namespace": testVaultNS, "name": testVaultName},
				"spec": map[string]any{
					"clientConfig": map[string]any{"url": appURL},
				},
			}
			_ = json.NewEncoder(w).Encode(ab)
		default:
			w.WriteHeader(http.StatusNotFound)
			_ = json.NewEncoder(w).Encode(kerr.NewNotFound(schema.GroupResource{}, r.URL.Path).Status())
		}
	}))
	t.Cleanup(srv.Close)

	kc, err := kubernetes.NewForConfig(&rest.Config{Host: srv.URL})
	if err != nil {
		t.Fatalf("failed to create test kubeClient: %v", err)
	}
	return kc
}

func TestDatabaseGenerators(t *testing.T) {
	const (
		ns          = "demo"
		vaultNS     = "vault-ns"
		vaultName   = "vault"
		clusterName = "c1"
		roleName    = "db-role"
		seName      = "db-se"
	)

	srb := &engineapi.SecretRoleBinding{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "my-srb"},
	}
	vs := &vaultv1a2.VaultServer{
		ObjectMeta: metav1.ObjectMeta{Namespace: vaultNS, Name: vaultName},
	}
	vpb := &policyapi.VaultPolicyBinding{
		ObjectMeta: metav1.ObjectMeta{Namespace: vaultNS, Name: srb.VaultPolicyBindingName()},
		Spec:       policyapi.VaultPolicyBindingSpec{VaultRoleName: "k8s.c1.vault-ns.srb-demo-my-srb"},
	}

	cases := []struct {
		kind   string
		seType vaultv1a2.SecretEngineType
		role   client.Object
		seCfg  engineapi.SecretEngineConfiguration
	}{
		{
			kind:   engineapi.ResourceKindDruidRole,
			seType: vaultv1a2.SecretEngineTypeDruid,
			role:   &engineapi.DruidRole{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: roleName}, Spec: engineapi.DruidRoleSpec{SecretEngineRef: corev1.LocalObjectReference{Name: seName}}},
			seCfg:  engineapi.SecretEngineConfiguration{Druid: &engineapi.DruidConfiguration{}},
		},
		{
			kind:   engineapi.ResourceKindElasticsearchRole,
			seType: vaultv1a2.SecretEngineTypeElasticsearch,
			role:   &engineapi.ElasticsearchRole{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: roleName}, Spec: engineapi.ElasticsearchRoleSpec{SecretEngineRef: corev1.LocalObjectReference{Name: seName}}},
			seCfg:  engineapi.SecretEngineConfiguration{Elasticsearch: &engineapi.ElasticsearchConfiguration{}},
		},
		{
			kind:   engineapi.ResourceKindEtcdRole,
			seType: vaultv1a2.SecretEngineTypeEtcd,
			role:   &engineapi.EtcdRole{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: roleName}, Spec: engineapi.EtcdRoleSpec{SecretEngineRef: corev1.LocalObjectReference{Name: seName}}},
			seCfg:  engineapi.SecretEngineConfiguration{Etcd: &engineapi.EtcdConfiguration{}},
		},
		{
			kind:   engineapi.ResourceKindHanaDBRole,
			seType: vaultv1a2.SecretEngineTypeHanaDB,
			role:   &engineapi.HanaDBRole{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: roleName}, Spec: engineapi.HanaDBRoleSpec{SecretEngineRef: corev1.LocalObjectReference{Name: seName}}},
			seCfg:  engineapi.SecretEngineConfiguration{HanaDB: &engineapi.HanaDBConfiguration{}},
		},
		{
			kind:   engineapi.ResourceKindIgniteRole,
			seType: vaultv1a2.SecretEngineTypeIgnite,
			role:   &engineapi.IgniteRole{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: roleName}, Spec: engineapi.IgniteRoleSpec{SecretEngineRef: corev1.LocalObjectReference{Name: seName}}},
			seCfg:  engineapi.SecretEngineConfiguration{Ignite: &engineapi.IgniteConfiguration{}},
		},
		{
			kind:   engineapi.ResourceKindKafkaRole,
			seType: vaultv1a2.SecretEngineTypeKafka,
			role:   &engineapi.KafkaRole{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: roleName}, Spec: engineapi.KafkaRoleSpec{SecretEngineRef: corev1.LocalObjectReference{Name: seName}}},
			seCfg:  engineapi.SecretEngineConfiguration{Kafka: &engineapi.KafkaConfiguration{}},
		},
		{
			kind:   engineapi.ResourceKindMariaDBRole,
			seType: vaultv1a2.SecretEngineTypeMariaDB,
			role:   &engineapi.MariaDBRole{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: roleName}, Spec: engineapi.MariaDBRoleSpec{SecretEngineRef: corev1.LocalObjectReference{Name: seName}}},
			seCfg:  engineapi.SecretEngineConfiguration{MariaDB: &engineapi.MariaDBConfiguration{}},
		},
		{
			kind:   engineapi.ResourceKindMilvusRole,
			seType: vaultv1a2.SecretEngineTypeMilvus,
			role:   &engineapi.MilvusRole{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: roleName}, Spec: engineapi.MilvusRoleSpec{SecretEngineRef: corev1.LocalObjectReference{Name: seName}}},
			seCfg:  engineapi.SecretEngineConfiguration{Milvus: &engineapi.MilvusConfiguration{}},
		},
		{
			kind:   engineapi.ResourceKindMongoDBRole,
			seType: vaultv1a2.SecretEngineTypeMongoDB,
			role:   &engineapi.MongoDBRole{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: roleName}, Spec: engineapi.MongoDBRoleSpec{SecretEngineRef: corev1.LocalObjectReference{Name: seName}}},
			seCfg:  engineapi.SecretEngineConfiguration{MongoDB: &engineapi.MongoDBConfiguration{}},
		},
		{
			kind:   engineapi.ResourceKindMSSQLServerRole,
			seType: vaultv1a2.SecretEngineTypeMSSQLServer,
			role:   &engineapi.MSSQLServerRole{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: roleName}, Spec: engineapi.MSSQLServerRoleSpec{SecretEngineRef: corev1.LocalObjectReference{Name: seName}}},
			seCfg:  engineapi.SecretEngineConfiguration{MSSQLServer: &engineapi.MSSQLServerConfiguration{}},
		},
		{
			kind:   engineapi.ResourceKindMySQLRole,
			seType: vaultv1a2.SecretEngineTypeMySQL,
			role:   &engineapi.MySQLRole{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: roleName}, Spec: engineapi.MySQLRoleSpec{SecretEngineRef: corev1.LocalObjectReference{Name: seName}}},
			seCfg:  engineapi.SecretEngineConfiguration{MySQL: &engineapi.MySQLConfiguration{}},
		},
		{
			kind:   engineapi.ResourceKindNeo4jRole,
			seType: vaultv1a2.SecretEngineTypeNeo4j,
			role:   &engineapi.Neo4jRole{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: roleName}, Spec: engineapi.Neo4jRoleSpec{SecretEngineRef: corev1.LocalObjectReference{Name: seName}}},
			seCfg:  engineapi.SecretEngineConfiguration{Neo4j: &engineapi.Neo4jConfiguration{}},
		},
		{
			kind:   engineapi.ResourceKindOracleRole,
			seType: vaultv1a2.SecretEngineTypeOracle,
			role:   &engineapi.OracleRole{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: roleName}, Spec: engineapi.OracleRoleSpec{SecretEngineRef: corev1.LocalObjectReference{Name: seName}}},
			seCfg:  engineapi.SecretEngineConfiguration{Oracle: &engineapi.OracleConfiguration{}},
		},
		{
			kind:   engineapi.ResourceKindPostgresRole,
			seType: vaultv1a2.SecretEngineTypePostgres,
			role:   &engineapi.PostgresRole{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: roleName}, Spec: engineapi.PostgresRoleSpec{SecretEngineRef: corev1.LocalObjectReference{Name: seName}}},
			seCfg:  engineapi.SecretEngineConfiguration{Postgres: &engineapi.PostgresConfiguration{}},
		},
		{
			kind:   engineapi.ResourceKindQdrantRole,
			seType: vaultv1a2.SecretEngineTypeQdrant,
			role:   &engineapi.QdrantRole{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: roleName}, Spec: engineapi.QdrantRoleSpec{SecretEngineRef: corev1.LocalObjectReference{Name: seName}}},
			seCfg:  engineapi.SecretEngineConfiguration{Qdrant: &engineapi.QdrantConfiguration{}},
		},
		{
			kind:   engineapi.ResourceKindRabbitMQRole,
			seType: vaultv1a2.SecretEngineTypeRabbitMQ,
			role:   &engineapi.RabbitMQRole{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: roleName}, Spec: engineapi.RabbitMQRoleSpec{SecretEngineRef: corev1.LocalObjectReference{Name: seName}}},
			seCfg:  engineapi.SecretEngineConfiguration{RabbitMQ: &engineapi.RabbitMQConfiguration{}},
		},
		{
			kind:   engineapi.ResourceKindRedisRole,
			seType: vaultv1a2.SecretEngineTypeRedis,
			role:   &engineapi.RedisRole{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: roleName}, Spec: engineapi.RedisRoleSpec{SecretEngineRef: corev1.LocalObjectReference{Name: seName}}},
			seCfg:  engineapi.SecretEngineConfiguration{Redis: &engineapi.RedisConfiguration{}},
		},
		{
			kind:   engineapi.ResourceKindSolrRole,
			seType: vaultv1a2.SecretEngineTypeSolr,
			role:   &engineapi.SolrRole{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: roleName}, Spec: engineapi.SolrRoleSpec{SecretEngineRef: corev1.LocalObjectReference{Name: seName}}},
			seCfg:  engineapi.SecretEngineConfiguration{Solr: &engineapi.SolrConfiguration{}},
		},
		{
			kind:   engineapi.ResourceKindWeaviateRole,
			seType: vaultv1a2.SecretEngineTypeWeaviate,
			role:   &engineapi.WeaviateRole{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: roleName}, Spec: engineapi.WeaviateRoleSpec{SecretEngineRef: corev1.LocalObjectReference{Name: seName}}},
			seCfg:  engineapi.SecretEngineConfiguration{Weaviate: &engineapi.WeaviateConfiguration{}},
		},
	}

	kubeLocal := newTestKubeClient(t, false, clusterName, "")
	kubeDist := newTestKubeClient(t, true, clusterName, "https://vault.slice.local:8200")

	for _, tc := range cases {
		t.Run(tc.kind, func(t *testing.T) {
			se := &engineapi.SecretEngine{
				ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: seName},
				Spec: engineapi.SecretEngineSpec{
					SecretEngineConfiguration: tc.seCfg,
				},
			}
			se.Spec.VaultRef.Namespace = vaultNS
			se.Spec.VaultRef.Name = vaultName

			mc := newMemClient(tc.role, se, vs, vpb)
			keys := map[string]string{"username": "db-user", "password": "db-pass"}

			gen, err := NewGenerator([]string{tc.kind, roleName}, srb, keys, mc, kubeDist)
			if err != nil {
				t.Fatalf("NewGenerator failed: %v", err)
			}

			url, err := gen.GetVaultServerURL()
			if err != nil || url != "https://vault.slice.local:8200" {
				t.Fatalf("GetVaultServerURL = (%q, %v), want %q", url, err, "https://vault.slice.local:8200")
			}

			vaultRole, err := gen.GetVaultRoleName()
			if err != nil || vaultRole != vpb.Spec.VaultRoleName {
				t.Fatalf("GetVaultRoleName = (%q, %v), want %q", vaultRole, err, vpb.Spec.VaultRoleName)
			}

			out, err := gen.Generate()
			if err != nil {
				t.Fatalf("Generate failed: %v", err)
			}

			var objs []api.SecretObject
			if err := yaml.Unmarshal([]byte(out), &objs); err != nil {
				t.Fatalf("unmarshal YAML failed: %v", err)
			}
			if len(objs) != 2 {
				t.Fatalf("got %d objects, want 2", len(objs))
			}

			wantPath := "/k8s." + clusterName + "." + string(tc.seType) + "." + ns + "." + seName + "/creds/k8s." + clusterName + "." + ns + "." + roleName
			for _, obj := range objs {
				if obj.SecretPath != wantPath {
					t.Errorf("SecretPath = %q, want %q", obj.SecretPath, wantPath)
				}
			}

			// Verify local VaultServer URL and Status.Path precedence.
			se.Status.Path = "k8s.spoke-a." + string(tc.seType) + "." + ns + "." + seName
			mcWithStatus := newMemClient(tc.role, se, vs, vpb)
			genLocal, err := NewGenerator([]string{tc.kind, roleName}, srb, keys, mcWithStatus, kubeLocal)
			if err != nil {
				t.Fatalf("NewGenerator local failed: %v", err)
			}
			localURL, err := genLocal.GetVaultServerURL()
			if err != nil || localURL != "http://vault.vault-ns:8200" {
				t.Fatalf("local GetVaultServerURL = (%q, %v), want http://vault.vault-ns:8200", localURL, err)
			}
			outLocal, err := genLocal.Generate()
			if err != nil {
				t.Fatalf("local Generate failed: %v", err)
			}
			if !strings.Contains(outLocal, "/k8s.spoke-a.") {
				t.Fatalf("expected Status.Path in output, got:\n%s", outLocal)
			}
		})
	}
}

func TestPKIGenerator(t *testing.T) {
	const (
		ns          = "demo"
		vaultNS     = "vault-ns"
		vaultName   = "vault"
		clusterName = "c1"
		roleName    = "pki-role"
		seName      = "pki-se"
	)

	srb := &engineapi.SecretRoleBinding{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "pki-srb"},
	}
	vs := &vaultv1a2.VaultServer{
		ObjectMeta: metav1.ObjectMeta{Namespace: vaultNS, Name: vaultName},
	}
	vpb := &policyapi.VaultPolicyBinding{
		ObjectMeta: metav1.ObjectMeta{Namespace: vaultNS, Name: srb.VaultPolicyBindingName()},
		Spec:       policyapi.VaultPolicyBindingSpec{VaultRoleName: "k8s.c1.vault-ns.srb-demo-pki-srb"},
	}
	role := &engineapi.PKIRole{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: roleName},
		Spec:       engineapi.PKIRoleSpec{SecretEngineRef: corev1.LocalObjectReference{Name: seName}},
	}
	se := &engineapi.SecretEngine{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: seName},
		Spec: engineapi.SecretEngineSpec{
			SecretEngineConfiguration: engineapi.SecretEngineConfiguration{
				PKI: &engineapi.PKIConfiguration{IsRootCA: true},
			},
		},
	}
	se.Spec.VaultRef.Namespace = vaultNS
	se.Spec.VaultRef.Name = vaultName

	kc := newMemClient(role, se, vs, vpb)
	kube := newTestKubeClient(t, true, clusterName, "https://vault.slice.local:8200")

	keys := map[string]string{"certificate": "tls.crt", "private_key": "tls.key"}
	secretArgs := map[string]string{"common_name": "app.example.com", "ttl": "24h"}

	gen, err := NewGenerator([]string{engineapi.ResourceKindPKIRole, roleName}, srb, keys, kc, kube, api.WithSecretArgs(secretArgs))
	if err != nil {
		t.Fatalf("NewGenerator PKIRole failed: %v", err)
	}

	out, err := gen.Generate()
	if err != nil {
		t.Fatalf("PKI Generate failed: %v", err)
	}

	var objs []api.SecretObject
	if err := yaml.Unmarshal([]byte(out), &objs); err != nil {
		t.Fatalf("unmarshal YAML failed: %v", err)
	}
	if len(objs) != 2 {
		t.Fatalf("got %d objects, want 2", len(objs))
	}

	wantPath := "/k8s.c1.pki.demo.pki-se/issue/k8s.c1.demo.pki-role"
	for _, obj := range objs {
		if obj.SecretPath != wantPath {
			t.Errorf("SecretPath = %q, want %q", obj.SecretPath, wantPath)
		}
		if obj.Method != "PUT" {
			t.Errorf("Method = %q, want PUT", obj.Method)
		}
		if obj.SecretArgs["common_name"] != "app.example.com" || obj.SecretArgs["ttl"] != "24h" {
			t.Errorf("unexpected SecretArgs: %+v", obj.SecretArgs)
		}
	}
}

func TestCloudGeneratorsAndErrors(t *testing.T) {
	const (
		ns          = "demo"
		vaultNS     = "vault-ns"
		vaultName   = "vault"
		clusterName = "c1"
		seName      = "cloud-se"
	)

	srb := &engineapi.SecretRoleBinding{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "cloud-srb"},
	}
	vs := &vaultv1a2.VaultServer{
		ObjectMeta: metav1.ObjectMeta{Namespace: vaultNS, Name: vaultName},
	}
	vpb := &policyapi.VaultPolicyBinding{
		ObjectMeta: metav1.ObjectMeta{Namespace: vaultNS, Name: srb.VaultPolicyBindingName()},
		Spec:       policyapi.VaultPolicyBindingSpec{VaultRoleName: "k8s.c1.vault-ns.srb-demo-cloud-srb"},
	}

	awsRole := &engineapi.AWSRole{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "aws-role"},
		Spec: engineapi.AWSRoleSpec{
			SecretEngineRef: corev1.LocalObjectReference{Name: seName},
			CredentialType:  engineapi.AWSCredentialAssumedRole,
		},
	}
	awsSE := &engineapi.SecretEngine{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: seName},
		Spec:       engineapi.SecretEngineSpec{SecretEngineConfiguration: engineapi.SecretEngineConfiguration{AWS: &engineapi.AWSConfiguration{}}},
	}
	awsSE.Spec.VaultRef.Namespace = vaultNS
	awsSE.Spec.VaultRef.Name = vaultName

	kube := newTestKubeClient(t, false, clusterName, "")
	kc := newMemClient(awsRole, awsSE, vs, vpb)

	gen, err := NewGenerator([]string{engineapi.ResourceKindAWSRole, "aws-role"}, srb, map[string]string{"access_key": "ak"}, kc, kube)
	if err != nil {
		t.Fatalf("NewGenerator AWSRole failed: %v", err)
	}
	out, err := gen.Generate()
	if err != nil {
		t.Fatalf("AWS Generate failed: %v", err)
	}
	if !strings.Contains(out, "/k8s.c1.aws.demo.cloud-se/sts/k8s.c1.demo.aws-role") {
		t.Fatalf("unexpected AWS path in:\n%s", out)
	}

	// Verify Azure & GCP generators and empty cluster name fallback to "-".
	azureRole := &engineapi.AzureRole{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "az-role"},
		Spec:       engineapi.AzureRoleSpec{SecretEngineRef: corev1.LocalObjectReference{Name: "az-se"}},
	}
	azureSE := &engineapi.SecretEngine{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "az-se"},
		Spec:       engineapi.SecretEngineSpec{SecretEngineConfiguration: engineapi.SecretEngineConfiguration{Azure: &engineapi.AzureConfiguration{}}},
	}
	azureSE.Spec.VaultRef.Namespace = vaultNS
	azureSE.Spec.VaultRef.Name = vaultName

	gcpRole := &engineapi.GCPRole{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "gcp-role"},
		Spec: engineapi.GCPRoleSpec{
			SecretEngineRef: corev1.LocalObjectReference{Name: "gcp-se"},
			SecretType:      engineapi.GCPSecretServiceAccountKey,
		},
	}
	gcpSE := &engineapi.SecretEngine{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "gcp-se"},
		Spec:       engineapi.SecretEngineSpec{SecretEngineConfiguration: engineapi.SecretEngineConfiguration{GCP: &engineapi.GCPConfiguration{}}},
	}
	gcpSE.Spec.VaultRef.Namespace = vaultNS
	gcpSE.Spec.VaultRef.Name = vaultName

	kubeNoCluster := newTestKubeClient(t, false, "", "")
	kcCloud := newMemClient(azureRole, azureSE, gcpRole, gcpSE, vs, vpb)

	azGen, err := NewGenerator([]string{engineapi.ResourceKindAzureRole, "az-role"}, srb, map[string]string{"client_id": "cid"}, kcCloud, kubeNoCluster)
	if err != nil {
		t.Fatalf("NewGenerator AzureRole failed: %v", err)
	}
	azOut, err := azGen.Generate()
	if err != nil {
		t.Fatalf("Azure Generate failed: %v", err)
	}
	if !strings.Contains(azOut, "k8s.-.azure.demo.az-se/creds/k8s.-.demo.az-role") {
		t.Fatalf("unexpected Azure path in:\n%s", azOut)
	}

	gcpGen, err := NewGenerator([]string{engineapi.ResourceKindGCPRole, "gcp-role"}, srb, map[string]string{"private_key_data": "key"}, kcCloud, kubeNoCluster)
	if err != nil {
		t.Fatalf("NewGenerator GCPRole failed: %v", err)
	}
	gcpOut, err := gcpGen.Generate()
	if err != nil {
		t.Fatalf("GCP Generate failed: %v", err)
	}
	if !strings.Contains(gcpOut, "/k8s.-.gcp.demo.gcp-se/roleset/k8s.-.demo.gcp-role/key") {
		t.Fatalf("unexpected GCP path in:\n%s", gcpOut)
	}

	// Invalid key should return sorted available keys error.
	badGen, err := NewGenerator([]string{engineapi.ResourceKindAWSRole, "aws-role"}, srb, map[string]string{"bogus": "x"}, kc, kube)
	if err != nil {
		t.Fatalf("NewGenerator failed: %v", err)
	}
	if _, err := badGen.Generate(); err == nil || !strings.Contains(err.Error(), "access_key, secret_key, security_token") {
		t.Fatalf("expected invalid key error with sorted keys, got: %v", err)
	}

	// Unknown role kind should fail.
	if _, err := NewGenerator([]string{"UnknownRole", "r"}, srb, map[string]string{"k": "v"}, kc, kube); err == nil {
		t.Fatal("expected error for unknown role kind")
	}
}
