package pact

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/pact-foundation/pact-go/v2/consumer"
	"github.com/pact-foundation/pact-go/v2/matchers"
	"github.com/replicatedhq/kotskinds/apis/kots/v1beta1"
	licensewrapper "github.com/replicatedhq/kotskinds/pkg/licensewrapper"
	"github.com/replicatedhq/replicated-sdk/pkg/handlers"
	"github.com/replicatedhq/replicated-sdk/pkg/k8sutil"
	"github.com/replicatedhq/replicated-sdk/pkg/store"
	"github.com/replicatedhq/replicated-sdk/pkg/util"
	"k8s.io/client-go/kubernetes/fake"
)

func TestSendCustomAppMetrics(t *testing.T) {
	// Happy path only

	testSendCustomAppMetrics(t, "Send valid custom app metrics", "A request to send custom app metrics", false)
}

func TestSendCustomAppMetrics_ReadOnlyMode(t *testing.T) {
	// Happy path only - read-only mode

	testSendCustomAppMetrics(t, "Send valid custom app metrics in read-only mode", "A request to send custom app metrics in read-only mode", true)
}

func testSendCustomAppMetrics(t *testing.T, name string, uponReceiving string, readOnlyMode bool) {
	channelSequence := int64(1)
	data := map[string]interface{}{
		"data": map[string]interface{}{
			"key1_string":         "val1",
			"key2_int":            5,
			"key3_float":          1.5,
			"key4_numeric_string": "1.6",
		},
	}
	customAppMetricsData, _ := json.Marshal(data)
	licenseID := "replicated-sdk-license-customer-0-license"
	channelID := "replicated-sdk-license-app-nightly"

	clientWriter := httptest.NewRecorder()
	clientRequest := &http.Request{
		Body: io.NopCloser(bytes.NewBuffer(customAppMetricsData)),
	}

	fakeClientSet := fake.NewSimpleClientset(
		k8sutil.CreateTestDeployment(util.GetReplicatedDeploymentName(), "default", "1", map[string]string{"app": "replicated"}),
		k8sutil.CreateTestReplicaSet("replicated-sdk-instance-replicaset", "default", "1"),
		k8sutil.CreateTestPod("replicated-sdk-instance-pod", "default", "replicated-sdk-instance-replicaset", map[string]string{"app": "replicated"}),
	)

	t.Run(name, func(t *testing.T) {
		pact := createPact()

		err := pact.
			AddInteraction().
			Given(name).
			UponReceiving(uponReceiving).
			WithCompleteRequest(consumer.Request{
				Method: http.MethodPost,
				Headers: matchers.MapMatcher{
					"User-Agent":                             matchers.String("Replicated-SDK/v0.0.0-unknown"),
					"Authorization":                          matchers.String(fmt.Sprintf("Basic %s", base64.StdEncoding.EncodeToString([]byte(fmt.Sprintf("%s:%s", licenseID, licenseID))))),
					"X-Replicated-DownstreamChannelID":       matchers.String(channelID),
					"X-Replicated-DownstreamChannelSequence": matchers.String(fmt.Sprintf("%d", channelSequence)),
				},
				Path: matchers.String("/application/custom-metrics"),
				Body: data,
			}).
			WithCompleteResponse(consumer.Response{
				Status: http.StatusOK,
			}).
			ExecuteTest(t, func(mockServer consumer.MockServerConfig) error {
				license := &v1beta1.License{
					Spec: v1beta1.LicenseSpec{
						LicenseID: licenseID,
						AppSlug:   "replicated-sdk-license-app",
						Endpoint:  fmt.Sprintf("http://%s:%d", mockServer.Host, mockServer.Port),
						ChannelID: channelID,
					},
				}

				storeOptions := store.InitInMemoryStoreOptions{
					License:               licensewrapper.LicenseWrapper{V1: license},
					LicenseFields:         nil,
					ReplicatedAppEndpoint: license.Spec.Endpoint,
					ChannelID:             license.Spec.ChannelID,
					ChannelSequence:       channelSequence,
					Namespace:             "default",
					ReadOnlyMode:          readOnlyMode,
				}
				store.InitInMemory(storeOptions)
				defer store.SetStore(nil)

				handlers.SetTestClientSet(fakeClientSet)
				handlers.SendCustomAppMetrics(clientWriter, clientRequest)
				if clientWriter.Code != http.StatusOK {
					return fmt.Errorf("expected status code %d but got %d", http.StatusOK, clientWriter.Code)
				}
				return nil
			})
		if err != nil {
			t.Fatalf("Error on ExecuteTest: %v", err)
		}
	})
}
