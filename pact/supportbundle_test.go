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
	mock_store "github.com/replicatedhq/replicated-sdk/pkg/store/mock"
	"github.com/replicatedhq/replicated-sdk/pkg/upstream"
)

const (
	supportBundlePactLicenseID = "support-bundle-pact-customer-0-license"
	supportBundlePactChannelID = "support-bundle-pact-app-nightly"
	supportBundlePactBundleID  = "pact-test-bundle-id"
)

// setupSupportBundleMockStore configures the mock store with the given
// endpoint. In pact-go v2 the mock server's address is only known inside an
// ExecuteTest callback, so this must be called from there.
func setupSupportBundleMockStore(t *testing.T, endpoint string) (*mock_store.MockStore, func()) {
	ctrl := gomock.NewController(t)

	mockStore := mock_store.NewMockStore(ctrl)
	mockStore.EXPECT().GetLicense().AnyTimes().Return(licensewrapper.LicenseWrapper{V1: &v1beta1.License{
		Spec: v1beta1.LicenseSpec{
			LicenseID: supportBundlePactLicenseID,
			Endpoint:  endpoint,
		},
	}})
	mockStore.EXPECT().GetReplicatedAppEndpoint().AnyTimes().Return("")
	mockStore.EXPECT().GetReplicatedID().AnyTimes().Return("support-bundle-pact-cluster-id")
	mockStore.EXPECT().GetAppID().AnyTimes().Return("support-bundle-pact-app")
	mockStore.EXPECT().GetChannelID().AnyTimes().Return(supportBundlePactChannelID)
	mockStore.EXPECT().GetChannelName().AnyTimes().Return("Nightly")
	mockStore.EXPECT().GetChannelSequence().AnyTimes().Return(int64(1))
	mockStore.EXPECT().GetAppStatus().AnyTimes().Return(appstatetypes.AppStatus{})
	mockStore.EXPECT().GetRunningImages().AnyTimes().Return(map[string][]string{})
	mockStore.EXPECT().GetNamespace().AnyTimes().Return("default")

	return mockStore, ctrl.Finish
}

func TestGetSupportBundleUploadURL(t *testing.T) {
	mockProvider := newPact(t)

	interaction := mockProvider.
		AddInteraction().
		Given("Support bundle upload enabled for customer").
		UponReceiving("A request to get a support bundle upload URL").
		WithCompleteRequest(consumer.Request{
			Method: http.MethodPost,
			Headers: matchers.MapMatcher{
				"User-Agent":    matchers.String("Replicated-SDK/v0.0.0-unknown"),
				"Authorization": matchers.String(fmt.Sprintf("Basic %s", base64.StdEncoding.EncodeToString([]byte(fmt.Sprintf("%s:%s", supportBundlePactLicenseID, supportBundlePactLicenseID))))),
			},
			Path: matchers.String("/v3/supportbundle/upload-url"),
		}).
		WithCompleteResponse(consumer.Response{
			Status: http.StatusOK,
			Headers: matchers.MapMatcher{
				"Content-Type": matchers.Term("application/json; charset=utf-8", `application\/json`),
			},
			Body: map[string]interface{}{
				"bundle_id":  matchers.Like("some-bundle-id"),
				"upload_url": matchers.Like("http://minio:9000/test-support-bundle/some-bundle-id/supportbundle.tar.gz"),
			},
		})

	if err := interaction.ExecuteTest(t, func(mockServer consumer.MockServerConfig) error {
		mockStore, cleanup := setupSupportBundleMockStore(t, fmt.Sprintf("http://%s:%d", mockServer.Host, mockServer.Port))
		defer cleanup()

		resp, err := upstream.GetSupportBundleUploadURL(mockStore)
		if err != nil {
			return fmt.Errorf("GetSupportBundleUploadURL returned error: %v", err)
		}
		if resp.BundleID == "" {
			return fmt.Errorf("expected non-empty bundle_id")
		}
		if resp.UploadURL == "" {
			return fmt.Errorf("expected non-empty upload_url")
		}
		return nil
	}); err != nil {
		t.Fatalf("Error on Verify: %v", err)
	}
}

func TestMarkSupportBundleUploaded(t *testing.T) {
	mockProvider := newPact(t)

	interaction := mockProvider.
		AddInteraction().
		Given("Support bundle upload enabled for customer").
		UponReceiving("A request to mark a support bundle as uploaded").
		WithCompleteRequest(consumer.Request{
			Method: http.MethodPost,
			Headers: matchers.MapMatcher{
				"User-Agent":    matchers.String("Replicated-SDK/v0.0.0-unknown"),
				"Authorization": matchers.String(fmt.Sprintf("Basic %s", base64.StdEncoding.EncodeToString([]byte(fmt.Sprintf("%s:%s", supportBundlePactLicenseID, supportBundlePactLicenseID))))),
				"Content-Type":  matchers.String("application/json"),
			},
			Path: matchers.String(fmt.Sprintf("/v3/supportbundle/%s/uploaded", supportBundlePactBundleID)),
			Body: map[string]interface{}{
				"channel_id": supportBundlePactChannelID,
			},
		}).
		WithCompleteResponse(consumer.Response{
			Status: http.StatusOK,
			Headers: matchers.MapMatcher{
				"Content-Type": matchers.Term("application/json; charset=utf-8", `application\/json`),
			},
			Body: map[string]interface{}{
				"slug": matchers.Like("2019-01-01@02:34"),
			},
		})

	if err := interaction.ExecuteTest(t, func(mockServer consumer.MockServerConfig) error {
		mockStore, cleanup := setupSupportBundleMockStore(t, fmt.Sprintf("http://%s:%d", mockServer.Host, mockServer.Port))
		defer cleanup()

		slug, err := upstream.MarkSupportBundleUploaded(mockStore, supportBundlePactBundleID)
		if err != nil {
			return fmt.Errorf("MarkSupportBundleUploaded returned error: %v", err)
		}
		if slug == "" {
			return fmt.Errorf("expected non-empty slug")
		}
		return nil
	}); err != nil {
		t.Fatalf("Error on Verify: %v", err)
	}
}
