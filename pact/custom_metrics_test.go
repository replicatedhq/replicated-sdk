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
	// The mock server's address is only known inside the ExecuteTest callback,
	// so Spec.Endpoint is set there; the other license fields are static.
	license := &v1beta1.License{
		Spec: v1beta1.LicenseSpec{
			LicenseID: "replicated-sdk-license-customer-0-license",
			AppSlug:   "replicated-sdk-license-app",
			ChannelID: "replicated-sdk-license-app-nightly",
		},
	}

	clientWriter := httptest.NewRecorder()
	clientRequest := &http.Request{
		Body: io.NopCloser(bytes.NewBuffer(customAppMetricsData)),
	}

	pactInteraction := func(p *consumer.V2HTTPMockProvider) *consumer.V2InteractionWithResponse {
		return p.
			AddInteraction().
			Given("Send valid custom app metrics").
			UponReceiving("A request to send custom app metrics").
			WithCompleteRequest(consumer.Request{
				Method: http.MethodPost,
				Headers: matchers.MapMatcher{
					"User-Agent":                             matchers.String("Replicated-SDK/v0.0.0-unknown"),
					"Authorization":                          matchers.String(fmt.Sprintf("Basic %s", base64.StdEncoding.EncodeToString([]byte(fmt.Sprintf("%s:%s", license.Spec.LicenseID, license.Spec.LicenseID))))),
					"X-Replicated-DownstreamChannelID":       matchers.String(license.Spec.ChannelID),
					"X-Replicated-DownstreamChannelSequence": matchers.String(fmt.Sprintf("%d", channelSequence)),
				},
				Path: matchers.String("/application/custom-metrics"),
				Body: data,
			}).
			WithCompleteResponse(consumer.Response{
				Status: http.StatusOK,
			})
	}
	fakeClientSet := fake.NewSimpleClientset(
		k8sutil.CreateTestDeployment(util.GetReplicatedDeploymentName(), "default", "1", map[string]string{"app": "replicated"}),
		k8sutil.CreateTestReplicaSet("replicated-sdk-instance-replicaset", "default", "1"),
		k8sutil.CreateTestPod("replicated-sdk-instance-pod", "default", "replicated-sdk-instance-replicaset", map[string]string{"app": "replicated"}),
	)
	t.Run("Send valid custom app metrics", func(t *testing.T) {
		mockProvider := newPact(t)

		err := pactInteraction(mockProvider).ExecuteTest(t, func(mockServer consumer.MockServerConfig) error {
			license.Spec.Endpoint = fmt.Sprintf("http://%s:%d", mockServer.Host, mockServer.Port)

			storeOptions := store.InitInMemoryStoreOptions{
				License:               licensewrapper.LicenseWrapper{V1: license},
				LicenseFields:         nil,
				ReplicatedAppEndpoint: license.Spec.Endpoint,
				ChannelID:             license.Spec.ChannelID,
				ChannelSequence:       channelSequence,
				Namespace:             "default",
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
			t.Fatalf("Error on Verify: %v", err)
		}
	})
}

func TestSendCustomAppMetrics_ReadOnlyMode(t *testing.T) {
	// Happy path only - read-only mode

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
	// The mock server's address is only known inside the ExecuteTest callback,
	// so Spec.Endpoint is set there; the other license fields are static.
	license := &v1beta1.License{
		Spec: v1beta1.LicenseSpec{
			LicenseID: "replicated-sdk-license-customer-0-license",
			AppSlug:   "replicated-sdk-license-app",
			ChannelID: "replicated-sdk-license-app-nightly",
		},
	}

	clientWriter := httptest.NewRecorder()
	clientRequest := &http.Request{
		Body: io.NopCloser(bytes.NewBuffer(customAppMetricsData)),
	}

	pactInteraction := func(p *consumer.V2HTTPMockProvider) *consumer.V2InteractionWithResponse {
		return p.
			AddInteraction().
			Given("Send valid custom app metrics in read-only mode").
			UponReceiving("A request to send custom app metrics in read-only mode").
			WithCompleteRequest(consumer.Request{
				Method: http.MethodPost,
				Headers: matchers.MapMatcher{
					"User-Agent":                             matchers.String("Replicated-SDK/v0.0.0-unknown"),
					"Authorization":                          matchers.String(fmt.Sprintf("Basic %s", base64.StdEncoding.EncodeToString([]byte(fmt.Sprintf("%s:%s", license.Spec.LicenseID, license.Spec.LicenseID))))),
					"X-Replicated-DownstreamChannelID":       matchers.String(license.Spec.ChannelID),
					"X-Replicated-DownstreamChannelSequence": matchers.String(fmt.Sprintf("%d", channelSequence)),
				},
				Path: matchers.String("/application/custom-metrics"),
				Body: data,
			}).
			WithCompleteResponse(consumer.Response{
				Status: http.StatusOK,
			})
	}
	fakeClientSet := fake.NewSimpleClientset(
		k8sutil.CreateTestDeployment(util.GetReplicatedDeploymentName(), "default", "1", map[string]string{"app": "replicated"}),
		k8sutil.CreateTestReplicaSet("replicated-sdk-instance-replicaset", "default", "1"),
		k8sutil.CreateTestPod("replicated-sdk-instance-pod", "default", "replicated-sdk-instance-replicaset", map[string]string{"app": "replicated"}),
	)
	t.Run("Send valid custom app metrics in read-only mode", func(t *testing.T) {
		mockProvider := newPact(t)

		err := pactInteraction(mockProvider).ExecuteTest(t, func(mockServer consumer.MockServerConfig) error {
			license.Spec.Endpoint = fmt.Sprintf("http://%s:%d", mockServer.Host, mockServer.Port)

			storeOptions := store.InitInMemoryStoreOptions{
				License:               licensewrapper.LicenseWrapper{V1: license},
				LicenseFields:         nil,
				ReplicatedAppEndpoint: license.Spec.Endpoint,
				ChannelID:             license.Spec.ChannelID,
				ChannelSequence:       channelSequence,
				Namespace:             "default",
				ReadOnlyMode:          true,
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
			t.Fatalf("Error on Verify: %v", err)
		}
	})
}
