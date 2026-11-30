package pact

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"testing"

	"github.com/golang/mock/gomock"
	"github.com/pact-foundation/pact-go/v2/consumer"
	"github.com/pact-foundation/pact-go/v2/matchers"
	"github.com/replicatedhq/kotskinds/apis/kots/v1beta1"
	licensewrapper "github.com/replicatedhq/kotskinds/pkg/licensewrapper"
	appstatetypes "github.com/replicatedhq/replicated-sdk/pkg/appstate/types"
	"github.com/replicatedhq/replicated-sdk/pkg/k8sutil"
	"github.com/replicatedhq/replicated-sdk/pkg/report"
	mock_store "github.com/replicatedhq/replicated-sdk/pkg/store/mock"
	"github.com/replicatedhq/replicated-sdk/pkg/util"
	"k8s.io/client-go/kubernetes/fake"
)

func TestSendInstanceData(t *testing.T) {
	clientset := fake.NewSimpleClientset(
		k8sutil.CreateTestDeployment(util.GetReplicatedDeploymentName(), "replicated-sdk-instance-namespace", "1", map[string]string{"app": "replicated-sdk-instance-app"}),
		k8sutil.CreateTestReplicaSet("replicated-sdk-instance-replicaset", "replicated-sdk-instance-namespace", "1"),
		k8sutil.CreateTestPod("replicated-sdk-instance-pod", "replicated-sdk-instance-namespace", "replicated-sdk-instance-replicaset", map[string]string{"app": "replicated-sdk-instance-app"}),
	)

	t.Setenv("REPLICATED_POD_NAME", "replicated-sdk-instance-pod")

	tests := []struct {
		name           string
		given          string
		uponReceiving  string
		licenseID      string
		channelID      string
		channelName    string
		includeAuth    bool
		responseStatus int
		wantErr        bool
	}{
		{
			name:           "successful instance data request",
			given:          "License exists and is not expired",
			uponReceiving:  "Instance data from the Replicated SDK",
			licenseID:      "replicated-sdk-instance-customer-0-license",
			channelID:      "replicated-sdk-instance-app-nightly",
			channelName:    "Nightly",
			includeAuth:    true,
			responseStatus: http.StatusOK,
			wantErr:        false,
		},
		{
			name:           "expired license should return error",
			given:          "License exists and is expired",
			uponReceiving:  "Instance data from the Replicated SDK",
			licenseID:      "replicated-sdk-instance-customer-2-license",
			channelID:      "replicated-sdk-instance-app-beta",
			channelName:    "Beta",
			includeAuth:    true,
			responseStatus: http.StatusForbidden,
			wantErr:        true,
		},
		{
			name:           "nonexistent license should return error",
			given:          "License does not exist",
			uponReceiving:  "Instance data from the Replicated SDK",
			licenseID:      "replicated-sdk-instance-customer-nonexistent-license",
			channelID:      "replicated-sdk-instance-app-beta",
			channelName:    "Beta",
			includeAuth:    true,
			responseStatus: http.StatusUnauthorized,
			wantErr:        true,
		},
		{
			name:           "unauthenticated instance data request should return error",
			given:          "License exists and is not expired",
			uponReceiving:  "An unauthenticated instance data request from the Replicated SDK",
			licenseID:      "replicated-sdk-instance-customer-0-license",
			channelID:      "replicated-sdk-instance-app-nightly",
			channelName:    "Nightly",
			includeAuth:    false,
			responseStatus: http.StatusUnauthorized,
			wantErr:        true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pact := createPact()

			headers := matchers.MapMatcher{
				"User-Agent":                             matchers.String("Replicated-SDK/v0.0.0-unknown"),
				"Content-Type":                           matchers.String("application/json"),
				"X-Replicated-K8sVersion":                matchers.Like("v1.25.3"),
				"X-Replicated-AppStatus":                 matchers.String("missing"),
				"X-Replicated-ClusterID":                 matchers.String("replicated-sdk-instance-cluster-id"),
				"X-Replicated-InstanceID":                matchers.String("replicated-sdk-instance-app"),
				"X-Replicated-DownstreamChannelID":       matchers.String(tt.channelID),
				"X-Replicated-DownstreamChannelSequence": matchers.String("1"),
			}
			if tt.includeAuth {
				headers["Authorization"] = matchers.String(fmt.Sprintf("Basic %s", base64.StdEncoding.EncodeToString([]byte(fmt.Sprintf("%s:%s", tt.licenseID, tt.licenseID)))))
			}

			err := pact.
				AddInteraction().
				Given(tt.given).
				UponReceiving(tt.uponReceiving).
				WithCompleteRequest(consumer.Request{
					Method:  http.MethodPost,
					Headers: headers,
					Path:    matchers.String("/kots_metrics/license_instance/info"),
					Body: map[string]interface{}{
						"resource_states": matchers.String("[]"),
					},
				}).
				WithCompleteResponse(consumer.Response{
					Status: tt.responseStatus,
				}).
				ExecuteTest(t, func(mockServer consumer.MockServerConfig) error {
					ctrl := gomock.NewController(t)
					defer ctrl.Finish()

					endpoint := fmt.Sprintf("http://%s:%d", mockServer.Host, mockServer.Port)
					mockStore := setupInstanceDataMockStore(ctrl, endpoint, tt.licenseID, tt.channelID, tt.channelName)

					if err := report.SendInstanceData(clientset, mockStore); (err != nil) != tt.wantErr {
						t.Errorf("SendInstanceData() error = %v, wantErr %v", err, tt.wantErr)
					}
					return nil
				})
			if err != nil {
				t.Fatalf("Error on ExecuteTest: %v", err)
			}
		})
	}
}

func setupInstanceDataMockStore(ctrl *gomock.Controller, endpoint string, licenseID string, channelID string, channelName string) *mock_store.MockStore {
	mockStore := mock_store.NewMockStore(ctrl)
	mockStore.EXPECT().GetLicense().Return(licensewrapper.LicenseWrapper{V1: &v1beta1.License{
		Spec: v1beta1.LicenseSpec{
			LicenseID: licenseID,
			Endpoint:  endpoint,
		},
	}})
	mockStore.EXPECT().GetNamespace().Times(2).Return("replicated-sdk-instance-namespace")
	mockStore.EXPECT().GetReplicatedID().Return("replicated-sdk-instance-cluster-id")
	mockStore.EXPECT().GetAppID().Return("replicated-sdk-instance-app")
	mockStore.EXPECT().GetChannelID().Return(channelID)
	mockStore.EXPECT().GetChannelName().Return(channelName)
	mockStore.EXPECT().GetChannelSequence().Return(int64(1))
	mockStore.EXPECT().GetAppStatus().Times(2).Return(appstatetypes.AppStatus{
		AppSlug:        "replicated-sdk-instance-app",
		Sequence:       1,
		State:          appstatetypes.StateMissing,
		ResourceStates: []appstatetypes.ResourceState{},
	})
	mockStore.EXPECT().GetRunningImages().AnyTimes().Return(map[string][]string{})

	return mockStore
}
