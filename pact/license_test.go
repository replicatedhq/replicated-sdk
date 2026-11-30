package pact

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"reflect"
	"testing"

	"github.com/pact-foundation/pact-go/v2/consumer"
	"github.com/pact-foundation/pact-go/v2/matchers"
	"github.com/replicatedhq/kotskinds/apis/kots/v1beta1"
	licensewrapper "github.com/replicatedhq/kotskinds/pkg/licensewrapper"
	"github.com/replicatedhq/replicated-sdk/pkg/license"
)

func TestGetLatestLicense(t *testing.T) {
	// 	sdkCustomerLicenseString := `apiVersion: kots.io/v1beta1
	// kind: License
	// metadata:
	//   name: replicatedsdklicenseappcustomer0
	// spec:
	//   licenseID: replicated-sdk-license-customer-0-license
	//   licenseType: trial
	//   customerName: Replicated SDK License App Customer 0
	//   appSlug: replicated-sdk-license-app
	//   channelID: replicated-sdk-license-app-nightly
	//   channelName: Nightly
	//   channels:
	//     - channelID: replicated-sdk-license-app-nightly
	//       channelName: Nightly
	//       isDefault: true
	//       endpoint: http://replicated-app:3000
	//   licenseSequence: 2
	//   endpoint: http://replicated-app:3000
	//   entitlements:
	//     expires_at:
	//       title: Expiration
	//       description: License Expiration
	//       value: '2050-01-01T01:23:46Z'
	//       valueType: String
	//       signature: {}
	//   isNewKotsUiEnabled: true
	//   isKotsInstallEnabled: true
	// `

	// 	sdkCustomerLicense, err := license.LoadLicenseFromBytes([]byte(sdkCustomerLicenseString))
	// 	if err != nil {
	// 		t.Fatalf("failed to load license from bytes: %v", err)
	// 	}

	type args struct {
		license licensewrapper.LicenseWrapper
	}
	tests := []struct {
		name    string
		given   string
		args    args
		want    *license.LicenseData
		wantErr bool
	}{
		// {
		// 	name:  "successful license sync",
		// 	given: "License exists, is not archived, and app exists",
		// 	args: args{
		// 		license: licensewrapper.LicenseWrapper{V1: &v1beta1.License{
		// 			Spec: v1beta1.LicenseSpec{
		// 				LicenseID: "replicated-sdk-license-customer-0-license",
		// 				AppSlug:   "replicated-sdk-license-app",
		// 			},
		// 		}},
		// 	},
		// 	want: &license.LicenseData{
		// 		LicenseBytes: []byte(sdkCustomerLicenseString),
		// 		License:      sdkCustomerLicense,
		// 	},
		// 	wantErr: false,
		// },
		{
			name:  "no license found",
			given: "License does not exist and app exists",
			args: args{
				license: licensewrapper.LicenseWrapper{V1: &v1beta1.License{
					Spec: v1beta1.LicenseSpec{
						LicenseID: "not-a-customer-license",
						AppSlug:   "replicated-sdk-license-app",
					},
				}},
			},
			wantErr: true,
		},
		// TODO: the following 3 tests are disabled because the pact provider
		// fixtures are missing entitlement specs and internal proxy config
		// needed by the GET /license/:appSlug handler. Fix the fixtures and
		// re-enable these tests.
		//
		// {
		// 	name:  "no app found",
		// 	given: "License exists, is not archived, and app does not exist",
		// 	args: args{
		// 		license: licensewrapper.LicenseWrapper{V1: &v1beta1.License{
		// 			Spec: v1beta1.LicenseSpec{
		// 				LicenseID: "replicated-sdk-license-customer-0-license",
		// 				AppSlug:   "not-an-app",
		// 			},
		// 		}},
		// 	},
		// 	wantErr: true,
		// },
		// {
		// 	name:  "license is not for this app",
		// 	given: "License exists, is not archived, app exists, but it's the wrong app",
		// 	args: args{
		// 		license: licensewrapper.LicenseWrapper{V1: &v1beta1.License{
		// 			Spec: v1beta1.LicenseSpec{
		// 				LicenseID: "replicated-sdk-license-customer-0-license",
		// 				AppSlug:   "replicated-sdk-instance-app",
		// 			},
		// 		}},
		// 	},
		// 	wantErr: true,
		// },
		// {
		// 	name:  "license is archived",
		// 	given: "License exists, but is archived, and app exists",
		// 	args: args{
		// 		license: licensewrapper.LicenseWrapper{V1: &v1beta1.License{
		// 			Spec: v1beta1.LicenseSpec{
		// 				LicenseID: "replicated-sdk-license-customer-archived-license",
		// 				AppSlug:   "replicated-sdk-license-app",
		// 			},
		// 		}},
		// 	},
		// 	wantErr: true,
		// },
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pact := createPact()

			err := pact.
				AddInteraction().
				Given(tt.given).
				UponReceiving("A request to get the latest license").
				WithCompleteRequest(consumer.Request{
					Method: http.MethodGet,
					Headers: matchers.MapMatcher{
						"User-Agent":    matchers.String("Replicated-SDK/v0.0.0-unknown"),
						"Authorization": matchers.String(fmt.Sprintf("Basic %s", base64.StdEncoding.EncodeToString([]byte(fmt.Sprintf("%s:%s", tt.args.license.GetLicenseID(), tt.args.license.GetLicenseID()))))),
					},
					Path: matchers.String(fmt.Sprintf("/license/%s", tt.args.license.GetAppSlug())),
				}).
				WithCompleteResponse(consumer.Response{
					Status: http.StatusUnauthorized,
				}).
				ExecuteTest(t, func(mockServer consumer.MockServerConfig) error {
					// GetLatestLicense resolves the endpoint from the license
					// wrapper when none is given; point it at the mock server.
					got, err := license.GetLatestLicense(tt.args.license, fmt.Sprintf("http://%s:%d", mockServer.Host, mockServer.Port))
					if (err != nil) != tt.wantErr {
						t.Errorf("GetLatestLicense() error = %v, wantErr %v", err, tt.wantErr)
					}

					if !reflect.DeepEqual(got, tt.want) {
						t.Errorf("GetLatestLicense() got = %v, want %v", got, tt.want)
					}

					return nil
				})
			if err != nil {
				t.Fatalf("Error on ExecuteTest: %v", err)
			}
		})
	}
}
