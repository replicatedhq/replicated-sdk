package handlers

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"

	sdklicense "github.com/replicatedhq/replicated-sdk/pkg/license"
	"github.com/replicatedhq/replicated-sdk/pkg/store"
	"github.com/stretchr/testify/require"
)

func TestGetLicenseInfoInstalledLicense(t *testing.T) {
	t.Setenv("DISABLE_OUTBOUND_CONNECTIONS", "true")
	t.Setenv("KUBECONFIG", filepath.Join(t.TempDir(), "missing"))
	t.Cleanup(func() { store.SetStore(nil) })

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("air-gap license info unexpectedly contacted the upstream server")
		http.Error(w, "unexpected upstream request", http.StatusBadGateway)
	}))
	t.Cleanup(upstream.Close)

	for _, version := range []string{"v1beta1", "v1beta2"} {
		for _, tc := range []struct {
			name             string
			fields           string
			multiNode        bool
			disasterRecovery bool
		}{
			{name: "multi-node only", fields: `"isEmbeddedClusterMultiNodeEnabled":true,"isDisasterRecoverySupported":false`, multiNode: true},
			{name: "disaster recovery only", fields: `"isEmbeddedClusterMultiNodeEnabled":false,"isDisasterRecoverySupported":true`, disasterRecovery: true},
			{name: "unset fields", fields: ""},
		} {
			t.Run(version+"/"+tc.name, func(t *testing.T) {
				license, err := sdklicense.LoadLicenseFromBytes([]byte(licenseInfoTestDocument(version, tc.fields)))
				require.NoError(t, err)
				store.InitInMemory(store.InitInMemoryStoreOptions{License: license, ReplicatedAppEndpoint: upstream.URL})

				response := httptest.NewRecorder()
				GetLicenseInfo(response, httptest.NewRequest(http.MethodGet, "/api/v1/license/info", nil))
				requireLicenseInfoFlags(t, response, tc.multiNode, tc.disasterRecovery)
				require.Empty(t, response.Header().Get("X-Replicated-Served-From-Cache"))
			})
		}
	}
}

func TestGetLicenseInfoRefreshAndCache(t *testing.T) {
	t.Setenv("DISABLE_OUTBOUND_CONNECTIONS", "false")
	t.Setenv("KUBECONFIG", filepath.Join(t.TempDir(), "missing"))
	t.Cleanup(func() { store.SetStore(nil) })

	original := licenseInfoTestDocument("v1beta1", `"isEmbeddedClusterMultiNodeEnabled":false,"isDisasterRecoverySupported":true`)
	updated := licenseInfoTestDocument("v1beta1", `"isEmbeddedClusterMultiNodeEnabled":true,"isDisasterRecoverySupported":false`)
	initialLicense, err := sdklicense.LoadLicenseFromBytes([]byte(original))
	require.NoError(t, err)

	var requests atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/license/test-app" {
			http.NotFound(w, r)
			return
		}
		switch requests.Add(1) {
		case 1:
			io.WriteString(w, original)
		case 2:
			io.WriteString(w, updated)
		default:
			http.Error(w, "upstream unavailable", http.StatusServiceUnavailable)
		}
	}))
	t.Cleanup(upstream.Close)
	store.InitInMemory(store.InitInMemoryStoreOptions{License: initialLicense, ReplicatedAppEndpoint: upstream.URL})

	for _, tc := range []struct {
		name             string
		multiNode        bool
		disasterRecovery bool
		cacheHeader      string
	}{
		{name: "original", disasterRecovery: true},
		{name: "updated", multiNode: true},
		{name: "upstream unavailable", multiNode: true, cacheHeader: "true"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			response := httptest.NewRecorder()
			GetLicenseInfo(response, httptest.NewRequest(http.MethodGet, "/api/v1/license/info", nil))
			requireLicenseInfoFlags(t, response, tc.multiNode, tc.disasterRecovery)
			require.Equal(t, tc.cacheHeader, response.Header().Get("X-Replicated-Served-From-Cache"))
		})
	}
	require.EqualValues(t, 3, requests.Load())
}

func licenseInfoTestDocument(version, fields string) string {
	if fields != "" {
		fields = "," + fields
	}
	return fmt.Sprintf(`{"apiVersion":"kots.io/%s","kind":"License","spec":{"appSlug":"test-app","licenseID":"test-license"%s}}`, version, fields)
}

func requireLicenseInfoFlags(t *testing.T, response *httptest.ResponseRecorder, multiNode, disasterRecovery bool) {
	t.Helper()
	require.Equal(t, http.StatusOK, response.Code)
	var body map[string]any
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &body))
	require.Equal(t, multiNode, body["isEmbeddedClusterMultiNodeEnabled"])
	require.Equal(t, disasterRecovery, body["isDisasterRecoverySupported"])
}
