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

	// sdkCustomerLicense, err := license.LoadLicenseFromBytes([]byte(sdkCustomerLicenseString))
	// if err != nil {
	// 	t.Fatalf("failed to load license from bytes: %v", err)
	// }

	type args struct {
		license  licensewrapper.LicenseWrapper
		endpoint string
	}
	tests := []struct {
		name            string
		args            args
		pactInteraction func(p *consumer.V2HTTPMockProvider) *consumer.V2InteractionWithResponse
		want            *license.LicenseData
		wantErr         bool
	}{
		// {
		// 	name: "successful license sync",
		// 	args: args{
		// 		license: &v1beta1.License{
		// 			Spec: v1beta1.LicenseSpec{
		// 				LicenseID: "replicated-sdk-license-customer-0-license",
		// 				AppSlug:   "replicated-sdk-license-app",
		// 				Endpoint:  fmt.Sprintf("http://%s:%d", pact.Host, pact.Server.Port),
		// 			},
		// 		},
		// 	},
		// 	pactInteraction: func() {
		// 		pact.
		// 			AddInteraction().
		// 			Given("License exists, is not archived, and app exists").
		// 			UponReceiving("A request to get the latest license").
		// 			WithRequest(dsl.Request{
		// 				Method: http.MethodGet,
		// 				Headers: dsl.MapMatcher{
		// 					"User-Agent":    dsl.String("Replicated-SDK/v0.0.0-unknown"),
		// 					"Authorization": dsl.String(fmt.Sprintf("Basic %s", base64.StdEncoding.EncodeToString([]byte(fmt.Sprintf("%s:%s", "replicated-sdk-license-customer-0-license", "replicated-sdk-license-customer-0-license"))))),
		// 				},
		// 				Path: dsl.String(fmt.Sprintf("/license/%s", "replicated-sdk-license-app")),
		// 			}).
		// 			WillRespondWith(dsl.Response{
		// 				Status: http.StatusOK,
		// 				Body:   dsl.Term(sdkCustomerLicenseString, sdkCustomerLicenseString), // can't exact match because the signature changes
		// 			})
		// 	},
		// 	want: &license.LicenseData{
		// 		LicenseBytes: []byte(sdkCustomerLicenseString),
		// 		License:      sdkCustomerLicense,
		// 	},
		// 	wantErr: false,
		// },
		{
			name: "no license found",
			args: args{
				license: licensewrapper.LicenseWrapper{V1: &v1beta1.License{
					Spec: v1beta1.LicenseSpec{
						LicenseID: "not-a-customer-license",
						AppSlug:   "replicated-sdk-license-app",
					},
				}},
			},
			pactInteraction: func(p *consumer.V2HTTPMockProvider) *consumer.V2InteractionWithResponse {
				return p.
					AddInteraction().
					Given("License does not exist and app exists").
					UponReceiving("A request to get the latest license").
					WithCompleteRequest(consumer.Request{
						Method: http.MethodGet,
						Headers: matchers.MapMatcher{
							"User-Agent":    matchers.String("Replicated-SDK/v0.0.0-unknown"),
							"Authorization": matchers.String(fmt.Sprintf("Basic %s", base64.StdEncoding.EncodeToString([]byte(fmt.Sprintf("%s:%s", "not-a-customer-license", "not-a-customer-license"))))),
						},
						Path: matchers.String(fmt.Sprintf("/license/%s", "replicated-sdk-license-app")),
					}).
					WithCompleteResponse(consumer.Response{
						Status: http.StatusUnauthorized,
					})
			},
			wantErr: true,
		},
		// TODO: the following 3 tests are disabled because the pact provider
		// fixtures are missing entitlement specs and internal proxy config
		// needed by the GET /license/:appSlug handler. Fix the fixtures and
		// re-enable these tests.
		//
		// {
		// 	name: "no app found",
		// 	args: args{
		// 		license: licensewrapper.LicenseWrapper{V1: &v1beta1.License{
		// 			Spec: v1beta1.LicenseSpec{
		// 				LicenseID: "replicated-sdk-license-customer-0-license",
		// 				AppSlug:   "not-an-app",
		// 				Endpoint:  fmt.Sprintf("http://%s:%d", pact.Host, pact.Server.Port),
		// 			},
		// 		}},
		// 	},
		// 	pactInteraction: func() {
		// 		pact.
		// 			AddInteraction().
		// 			Given("License exists, is not archived, and app does not exist").
		// 			UponReceiving("A request to get the latest license").
		// 			WithRequest(dsl.Request{
		// 				Method: http.MethodGet,
		// 				Headers: dsl.MapMatcher{
		// 					"User-Agent":    dsl.String("Replicated-SDK/v0.0.0-unknown"),
		// 					"Authorization": dsl.String(fmt.Sprintf("Basic %s", base64.StdEncoding.EncodeToString([]byte(fmt.Sprintf("%s:%s", "replicated-sdk-license-customer-0-license", "replicated-sdk-license-customer-0-license"))))),
		// 				},
		// 				Path: dsl.String(fmt.Sprintf("/license/%s", "not-an-app")),
		// 			}).
		// 			WillRespondWith(dsl.Response{
		// 				Status: http.StatusUnauthorized,
		// 			})
		// 	},
		// 	wantErr: true,
		// },
		// {
		// 	name: "license is not for this app",
		// 	args: args{
		// 		license: licensewrapper.LicenseWrapper{V1: &v1beta1.License{
		// 			Spec: v1beta1.LicenseSpec{
		// 				LicenseID: "replicated-sdk-license-customer-0-license",
		// 				AppSlug:   "replicated-sdk-instance-app",
		// 				Endpoint:  fmt.Sprintf("http://%s:%d", pact.Host, pact.Server.Port),
		// 			},
		// 		}},
		// 	},
		// 	pactInteraction: func() {
		// 		pact.
		// 			AddInteraction().
		// 			Given("License exists, is not archived, app exists, but it's the wrong app").
		// 			Given("App exists").
		// 			UponReceiving("A request to get the latest license").
		// 			WithRequest(dsl.Request{
		// 				Method: http.MethodGet,
		// 				Headers: dsl.MapMatcher{
		// 					"User-Agent":    dsl.String("Replicated-SDK/v0.0.0-unknown"),
		// 					"Authorization": dsl.String(fmt.Sprintf("Basic %s", base64.StdEncoding.EncodeToString([]byte(fmt.Sprintf("%s:%s", "replicated-sdk-license-customer-0-license", "replicated-sdk-license-customer-0-license"))))),
		// 				},
		// 				Path: dsl.String(fmt.Sprintf("/license/%s", "replicated-sdk-instance-app")),
		// 			}).
		// 			WillRespondWith(dsl.Response{
		// 				Status: http.StatusUnauthorized,
		// 			})
		// 	},
		// 	wantErr: true,
		// },
		// {
		// 	name: "license is archived",
		// 	args: args{
		// 		license: licensewrapper.LicenseWrapper{V1: &v1beta1.License{
		// 			Spec: v1beta1.LicenseSpec{
		// 				LicenseID: "replicated-sdk-license-customer-archived-license",
		// 				AppSlug:   "replicated-sdk-license-app",
		// 				Endpoint:  fmt.Sprintf("http://%s:%d", pact.Host, pact.Server.Port),
		// 			},
		// 		}},
		// 	},
		// 	pactInteraction: func() {
		// 		pact.
		// 			AddInteraction().
		// 			Given("License exists, but is archived, and app exists").
		// 			UponReceiving("A request to get the latest license").
		// 			WithRequest(dsl.Request{
		// 				Method: http.MethodGet,
		// 				Headers: dsl.MapMatcher{
		// 					"User-Agent":    dsl.String("Replicated-SDK/v0.0.0-unknown"),
		// 					"Authorization": dsl.String(fmt.Sprintf("Basic %s", base64.StdEncoding.EncodeToString([]byte(fmt.Sprintf("%s:%s", "replicated-sdk-license-customer-archived-license", "replicated-sdk-license-customer-archived-license"))))),
		// 				},
		// 				Path: dsl.String(fmt.Sprintf("/license/%s", "replicated-sdk-license-app")),
		// 			}).
		// 			WillRespondWith(dsl.Response{
		// 				Status: http.StatusForbidden,
		// 			})
		// 	},
		// 	wantErr: true,
		// },
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockProvider := newPact(t)

			err := tt.pactInteraction(mockProvider).ExecuteTest(t, func(mockServer consumer.MockServerConfig) error {
				// The endpoint argument is empty, so GetLatestLicense falls
				// back to the license's own endpoint; point it at the mock
				// server, whose address is only known inside this callback.
				tt.args.license.V1.Spec.Endpoint = fmt.Sprintf("http://%s:%d", mockServer.Host, mockServer.Port)

				got, err := license.GetLatestLicense(tt.args.license, tt.args.endpoint)
				if (err != nil) != tt.wantErr {
					t.Errorf("GetLatestLicense() error = %v, wantErr %v", err, tt.wantErr)
				}

				if !reflect.DeepEqual(got, tt.want) {
					t.Errorf("GetLatestLicense() got = %v, want %v", got, tt.want)
				}

				return nil
			})
			if err != nil {
				t.Fatalf("Error on Verify: %v", err)
			}
		})
	}
}
