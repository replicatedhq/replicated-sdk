package upstream

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/replicatedhq/kotskinds/apis/kots/v1beta1"
	licensewrapper "github.com/replicatedhq/kotskinds/pkg/licensewrapper"
	"github.com/replicatedhq/replicated-sdk/pkg/store"
	"github.com/replicatedhq/replicated-sdk/pkg/upstream/types"
	"github.com/stretchr/testify/require"
)

func TestGetUpdatesReportingHeaders(t *testing.T) {
	t.Setenv("KUBECONFIG", filepath.Join(t.TempDir(), "missing"))
	t.Setenv("KUBERNETES_MASTER", "")
	t.Setenv("KUBERNETES_SERVICE_HOST", "")
	t.Setenv("KUBERNETES_SERVICE_PORT", "")
	t.Setenv("REPLICATED_POD_NAME", "sdk-pod")

	previousStore := store.GetStore()
	t.Cleanup(func() { store.SetStore(previousStore) })

	for _, tt := range []struct {
		name           string
		helmManaged    string
		wantInstanceID string
	}{
		{
			name:           "ordinary update check reports the instance",
			helmManaged:    "false",
			wantInstanceID: "instance",
		},
		{
			name:        "update check keeps semver filtering when reporting is suppressed",
			helmManaged: "true",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("IS_HELM_MANAGED", tt.helmManaged)
			requests := make(chan *http.Request, 1)
			upstreamServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests <- r
				_, _ = w.Write([]byte(`{"channelReleases":[]}`))
			}))
			defer upstreamServer.Close()

			wrapper := licensewrapper.LicenseWrapper{V1: &v1beta1.License{
				Spec: v1beta1.LicenseSpec{AppSlug: "app", LicenseID: "license", ChannelID: "channel"},
			}}
			store.InitInMemory(store.InitInMemoryStoreOptions{
				AppID:                 "instance",
				ReplicatedID:          "cluster",
				License:               wrapper,
				ChannelID:             "channel",
				ChannelSequence:       42,
				ReplicatedAppEndpoint: upstreamServer.URL,
			})

			_, err := GetUpdates(store.GetStore(), wrapper, types.ReplicatedCursor{
				ChannelID:       "channel",
				ChannelSequence: 42,
			})
			require.NoError(t, err)

			request := <-requests
			require.Equal(t, "/release/app/pending", request.URL.Path)
			require.Equal(t, "42", request.URL.Query().Get("channelSequence"))
			require.Equal(t, "42", request.Header.Get("X-Replicated-DownstreamChannelSequence"))
			require.Equal(t, tt.wantInstanceID, request.Header.Get("X-Replicated-InstanceID"))
			user, pass, ok := request.BasicAuth()
			require.True(t, ok)
			require.Equal(t, "license", user)
			require.Equal(t, "license", pass)
		})
	}
}
