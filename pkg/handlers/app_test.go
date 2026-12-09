package handlers

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/replicatedhq/kotskinds/apis/kots/v1beta1"
	licensewrapper "github.com/replicatedhq/kotskinds/pkg/licensewrapper"
	"github.com/replicatedhq/replicated-sdk/pkg/meta/types"
	"github.com/replicatedhq/replicated-sdk/pkg/store"
	"github.com/replicatedhq/replicated-sdk/pkg/util"
	"github.com/stretchr/testify/require"
	"k8s.io/client-go/tools/clientcmd"
	clientcmdapi "k8s.io/client-go/tools/clientcmd/api"
)

func Test_validateCustomAppMetricsData(t *testing.T) {
	tests := []struct {
		name    string
		data    CustomAppMetricsData
		wantErr bool
	}{
		{
			name: "all values are valid",
			data: CustomAppMetricsData{
				"key1": "val1",
				"key2": 6,
				"key3": 6.6,
				"key4": true,
			},
			wantErr: false,
		},
		{
			name:    "no data",
			data:    CustomAppMetricsData{},
			wantErr: true,
		},
		{
			name: "array value",
			data: CustomAppMetricsData{
				"key1": 10,
				"key2": []string{"val1", "val2"},
			},
			wantErr: true,
		},
		{
			name: "map value",
			data: CustomAppMetricsData{
				"key1": 10,
				"key2": map[string]string{"key1": "val1"},
			},
			wantErr: true,
		},
		{
			name: "nil value",
			data: CustomAppMetricsData{
				"key1": nil,
				"key2": 4,
			},
			wantErr: true,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := validateCustomAppMetricsData(test.data)
			if test.wantErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}
		})
	}
}

func TestGetCurrentAppInfoEmbeddedCluster(t *testing.T) {
	t.Setenv("IS_HELM_MANAGED", "false")
	t.Cleanup(func() { store.SetStore(nil) })

	kubeAPI := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/namespaces/test/secrets/"+util.GetReplicatedSecretName() {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"apiVersion":"v1","kind":"Secret","data":{"integration-enabled":"dHJ1ZQ=="}}`))
	}))
	t.Cleanup(kubeAPI.Close)
	kubeconfig := filepath.Join(t.TempDir(), "kubeconfig")
	require.NoError(t, clientcmd.WriteToFile(clientcmdapi.Config{
		Clusters:       map[string]*clientcmdapi.Cluster{"test": {Server: kubeAPI.URL}},
		Contexts:       map[string]*clientcmdapi.Context{"test": {Cluster: "test"}},
		CurrentContext: "test",
	}, kubeconfig))
	t.Setenv("KUBECONFIG", kubeconfig)

	for _, tc := range []struct {
		name            string
		clusterID       string
		version         string
		integrationMode bool
	}{
		{name: "embedded cluster", clusterID: "cluster-123", version: "3.0.0+k8s-1.34"},
		{name: "embedded cluster without version", clusterID: "cluster-123"},
		{name: "version alone", version: "3.0.0+k8s-1.34"},
		{name: "plain Kubernetes"},
		{name: "integration mode", clusterID: "cluster-123", version: "3.0.0+k8s-1.34", integrationMode: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("EMBEDDED_CLUSTER_ID", tc.clusterID)
			t.Setenv("EMBEDDED_CLUSTER_VERSION", tc.version)
			var license licensewrapper.LicenseWrapper
			if tc.integrationMode {
				license.V1 = &v1beta1.License{Spec: v1beta1.LicenseSpec{LicenseType: "dev"}}
			}
			store.InitInMemory(store.InitInMemoryStoreOptions{License: license, Namespace: "test"})

			response := httptest.NewRecorder()
			GetCurrentAppInfo(response, httptest.NewRequest(http.MethodGet, "/api/v1/app/info", nil))

			require.Equal(t, http.StatusOK, response.Code)
			require.Equal(t, tc.integrationMode, response.Header().Get(MockDataHeader) == "true")
			var body map[string]any
			require.NoError(t, json.Unmarshal(response.Body.Bytes(), &body))
			require.Equal(t, tc.clusterID != "", body["isEmbeddedCluster"])
			if tc.clusterID != "" {
				require.Equal(t, tc.clusterID, body["embeddedClusterID"])
			} else {
				require.NotContains(t, body, "embeddedClusterID")
			}
			if tc.clusterID != "" && tc.version != "" {
				require.Equal(t, tc.version, body["embeddedClusterVersion"])
			} else {
				require.NotContains(t, body, "embeddedClusterVersion")
			}
		})
	}
}

func TestSendAppInstanceTagsRejectsOversizedData(t *testing.T) {
	t.Cleanup(func() { store.SetStore(nil) })
	store.InitInMemory(store.InitInMemoryStoreOptions{})

	body, err := json.Marshal(SendAppInstanceTagsRequest{
		Data: types.InstanceTagData{Tags: map[string]string{"key": strings.Repeat("x", types.MaxInstanceTagDataBytes)}},
	})
	require.NoError(t, err)

	response := httptest.NewRecorder()
	SendAppInstanceTags(response, httptest.NewRequest(http.MethodPost, "/api/v1/app/instance-tags", bytes.NewReader(body)))

	require.Equal(t, http.StatusBadRequest, response.Code)
	require.Contains(t, response.Body.String(), "65536-byte serialized JSON limit")
}
