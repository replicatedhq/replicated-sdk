package report

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/golang/mock/gomock"
	"github.com/gorilla/mux"
	"github.com/replicatedhq/kotskinds/apis/kots/v1beta1"
	licensewrapper "github.com/replicatedhq/kotskinds/pkg/licensewrapper"
	appstatetypes "github.com/replicatedhq/replicated-sdk/pkg/appstate/types"
	"github.com/replicatedhq/replicated-sdk/pkg/k8sutil"
	"github.com/replicatedhq/replicated-sdk/pkg/store"
	mock_store "github.com/replicatedhq/replicated-sdk/pkg/store/mock"
	"github.com/replicatedhq/replicated-sdk/pkg/util"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/kubernetes/fake"
)

func Test_SendInstanceData(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()
	mockStore := mock_store.NewMockStore(ctrl)

	respRecorder := httptest.NewRecorder()
	mockRouter := mux.NewRouter()
	mockServer := httptest.NewServer(mockRouter)
	defer mockServer.Close()
	mockRouter.Methods("POST").Path("/kots_metrics/license_instance/info").HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		respRecorder.Write([]byte("received instance data"))
		w.WriteHeader(http.StatusOK)
	})

	type args struct {
		clientset kubernetes.Interface
		sdkStore  store.Store
	}
	tests := []struct {
		name                  string
		args                  args
		env                   map[string]string
		isAirgap              bool
		mockStoreExpectations func()
	}{
		{
			name: "send online instance data",
			args: args{
				clientset: fake.NewSimpleClientset(
					k8sutil.CreateTestDeployment(util.GetReplicatedDeploymentName(), "test-namespace", "1", map[string]string{"app": "test-app"}),
					k8sutil.CreateTestReplicaSet("test-replicaset", "test-namespace", "1"),
					k8sutil.CreateTestPod("test-pod", "test-namespace", "test-replicaset", map[string]string{"app": "test-app"}),
				),
				sdkStore: mockStore,
			},
			env: map[string]string{
				"DISABLE_OUTBOUND_CONNECTIONS": "false",
				"REPLICATED_POD_NAME":          "test-pod",
			},
			isAirgap: false,
			mockStoreExpectations: func() {
				mockStore.EXPECT().GetLicense().Return(licensewrapper.LicenseWrapper{V1: &v1beta1.License{
					Spec: v1beta1.LicenseSpec{
						LicenseID: "test-license-id",
						Endpoint:  mockServer.URL,
					},
				}})
				mockStore.EXPECT().GetNamespace().Times(2).Return("test-namespace")
				mockStore.EXPECT().GetReplicatedID().Return("test-cluster-id")
				mockStore.EXPECT().GetAppID().Return("test-app")
				mockStore.EXPECT().GetChannelID().Return("test-app-nightly")
				mockStore.EXPECT().GetChannelName().Return("Test Channel")
				mockStore.EXPECT().GetChannelSequence().Return(int64(1))
				mockStore.EXPECT().GetAppStatus().Times(2).Return(appstatetypes.AppStatus{
					AppSlug:        "test-app",
					Sequence:       1,
					State:          appstatetypes.StateMissing,
					ResourceStates: []appstatetypes.ResourceState{},
				})
				mockStore.EXPECT().GetRunningImages().AnyTimes().Return(map[string][]string{})
			},
		},
		{
			name: "send airgap instance data",
			args: args{
				clientset: fake.NewSimpleClientset(
					k8sutil.CreateTestDeployment(util.GetReplicatedDeploymentName(), "test-namespace", "1", map[string]string{"app": "test-app"}),
					k8sutil.CreateTestReplicaSet("test-replicaset", "test-namespace", "1"),
					k8sutil.CreateTestPod("test-pod", "test-namespace", "test-replicaset", map[string]string{"app": "test-app"}),
				),
				sdkStore: mockStore,
			},
			env: map[string]string{
				"DISABLE_OUTBOUND_CONNECTIONS": "true",
				"REPLICATED_POD_NAME":          "test-pod",
			},
			isAirgap: true,
			mockStoreExpectations: func() {
				mockStore.EXPECT().GetLicense().Return(licensewrapper.LicenseWrapper{V1: &v1beta1.License{
					Spec: v1beta1.LicenseSpec{
						LicenseID: "test-license-id",
						Endpoint:  mockServer.URL,
					},
				}})
				mockStore.EXPECT().GetNamespace().Times(3).Return("test-namespace")
				mockStore.EXPECT().GetReplicatedID().Return("test-cluster-id")
				mockStore.EXPECT().GetAppID().Return("test-app")
				mockStore.EXPECT().GetChannelID().Return("test-app-nightly")
				mockStore.EXPECT().GetChannelName().Return("Test Channel")
				mockStore.EXPECT().GetChannelSequence().Return(int64(1))
				mockStore.EXPECT().GetAppStatus().Times(2).Return(appstatetypes.AppStatus{
					AppSlug:        "test-app",
					Sequence:       1,
					State:          appstatetypes.StateMissing,
					ResourceStates: []appstatetypes.ResourceState{},
				})
				mockStore.EXPECT().GetRunningImages().AnyTimes().Return(map[string][]string{})
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := require.New(t)

			for k, v := range tt.env {
				t.Setenv(k, v)
			}

			respRecorder.Body.Reset()

			tt.mockStoreExpectations()

			err := SendInstanceData(tt.args.clientset, tt.args.sdkStore)
			req.NoError(err)

			if !tt.isAirgap {
				req.Equal("received instance data", respRecorder.Body.String())
			} else {
				req.Equal("", respRecorder.Body.String())
			}
		})
	}
}

func TestRolloutReleaseHeaders(t *testing.T) {
	const (
		namespace = "test-namespace"
		podName   = "sdk-pod"
		rsName    = "sdk-replicaset"
		checksum  = "checksum/replicated-secret"
	)

	tests := []struct {
		name               string
		deploymentRevision string
		podRevision        string
		podChecksum        string
		channelSequence    int64
		wantReleaseHeaders bool
	}{
		{
			name: "current pod reports its release", deploymentRevision: "2", podRevision: "2",
			podChecksum: "current", channelSequence: 42, wantReleaseHeaders: true,
		},
		{
			name: "old pod can report metrics without stale release headers", deploymentRevision: "2", podRevision: "1",
			podChecksum: "current", channelSequence: 41,
		},
		{
			name: "old config is skipped before the deployment revision changes", deploymentRevision: "1", podRevision: "1",
			podChecksum: "previous", channelSequence: 41,
		},
		{
			name: "the current pod after a rollback can report an earlier release", deploymentRevision: "3", podRevision: "3",
			podChecksum: "current", channelSequence: 41, wantReleaseHeaders: true,
		},
		{
			name: "a missing ReplicaSet does not interrupt the request", deploymentRevision: "2",
			podChecksum: "current", channelSequence: 42,
		},
	}

	previousStore := store.GetStore()
	t.Cleanup(func() { store.SetStore(previousStore) })

	t.Setenv("IS_HELM_MANAGED", "true")
	t.Setenv("REPLICATED_POD_NAME", podName)

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			deployment := k8sutil.CreateTestDeployment(util.GetReplicatedDeploymentName(), namespace, tt.deploymentRevision, nil)
			deployment.Spec.Template.Annotations = map[string]string{checksum: "current"}
			pod := k8sutil.CreateTestPod(podName, namespace, rsName, nil)
			pod.Annotations = map[string]string{checksum: tt.podChecksum}
			objects := []runtime.Object{deployment, pod}
			if tt.podRevision != "" {
				objects = append(objects, k8sutil.CreateTestReplicaSet(rsName, namespace, tt.podRevision))
			}
			clientset := fake.NewSimpleClientset(objects...)
			store.InitInMemory(store.InitInMemoryStoreOptions{
				ReplicatedID:    "cluster",
				AppID:           "instance",
				Namespace:       namespace,
				ChannelID:       "channel",
				ChannelName:     "Stable",
				ChannelSequence: tt.channelSequence,
			})

			request := httptest.NewRequest(http.MethodPost, "/application/custom-metrics", nil)
			InjectInstanceDataHeaders(request, getInstanceData(store.GetStore(), clientset))
			require.Equal(t, "instance", request.Header.Get("X-Replicated-InstanceID"))
			require.Equal(t, "cluster", request.Header.Get("X-Replicated-ClusterID"))
			if tt.wantReleaseHeaders {
				require.Equal(t, "channel", request.Header.Get("X-Replicated-DownstreamChannelID"))
				require.Equal(t, strconv.FormatInt(tt.channelSequence, 10), request.Header.Get("X-Replicated-DownstreamChannelSequence"))
			} else {
				require.Empty(t, request.Header.Values("X-Replicated-DownstreamChannelID"))
				require.Empty(t, request.Header.Values("X-Replicated-DownstreamChannelName"))
				require.Empty(t, request.Header.Values("X-Replicated-DownstreamChannelSequence"))
			}
		})
	}
}
