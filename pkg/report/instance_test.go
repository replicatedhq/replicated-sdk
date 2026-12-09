package report

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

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
	appsv1 "k8s.io/api/apps/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/kubernetes/fake"
	"k8s.io/client-go/rest"
	k8stesting "k8s.io/client-go/testing"
)

func Test_SendInstanceData(t *testing.T) {
	// Only the caller-provided clientset can verify this Helm-managed pod.
	kubeconfig := filepath.Join(t.TempDir(), "config")
	require.NoError(t, os.WriteFile(kubeconfig, []byte("invalid: [kubeconfig"), 0600))
	t.Setenv("KUBECONFIG", kubeconfig)
	t.Setenv("IS_HELM_MANAGED", "true")

	ctrl := gomock.NewController(t)
	defer ctrl.Finish()
	mockStore := mock_store.NewMockStore(ctrl)

	respRecorder := httptest.NewRecorder()
	mockRouter := mux.NewRouter()
	mockServer := httptest.NewServer(mockRouter)
	defer mockServer.Close()
	reportedSequences := make(chan string, 1)
	mockRouter.Methods("POST").Path("/kots_metrics/license_instance/info").HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reportedSequences <- r.Header.Get("X-Replicated-DownstreamChannelSequence")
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
				req.Len(reportedSequences, 1)
				req.Equal("1", <-reportedSequences)
				req.Equal("received instance data", respRecorder.Body.String())
			} else {
				req.Equal("", respRecorder.Body.String())
			}
		})
	}
}

func TestSendInstanceDataRechecksRevisionAfterCollectingData(t *testing.T) {
	const (
		namespace = "test-namespace"
		podName   = "test-pod"
		rsName    = "test-replicaset"
	)
	t.Setenv("DISABLE_OUTBOUND_CONNECTIONS", "false")
	t.Setenv("REPLICATED_POD_NAME", podName)

	deploymentName := util.GetReplicatedDeploymentName()
	clientset := fake.NewSimpleClientset(
		k8sutil.CreateTestDeployment(deploymentName, namespace, "1", nil),
		k8sutil.CreateTestReplicaSet(rsName, namespace, "1"),
		k8sutil.CreateTestPod(podName, namespace, rsName, nil),
	)
	var updateErr error
	rolloutAdvanced := false
	clientset.PrependReactor("get", "secrets", func(action k8stesting.Action) (bool, runtime.Object, error) {
		// The SDK reads instance tags while collecting the report. Advance the
		// Deployment revision before it finishes collecting and starts sending.
		newDeployment := k8sutil.CreateTestDeployment(deploymentName, namespace, "2", nil)
		updateErr = clientset.Tracker().Update(appsv1.SchemeGroupVersion.WithResource("deployments"), newDeployment, namespace)
		rolloutAdvanced = true
		return false, nil, nil
	})

	sent := make(chan struct{}, 1)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sent <- struct{}{}
		w.WriteHeader(http.StatusOK)
	}))
	defer upstream.Close()

	previousStore := store.GetStore()
	t.Cleanup(func() { store.SetStore(previousStore) })
	store.InitInMemory(store.InitInMemoryStoreOptions{
		AppID:                 "instance",
		ReplicatedID:          "cluster",
		Namespace:             namespace,
		ChannelID:             "channel",
		ChannelSequence:       41,
		ReplicatedAppEndpoint: upstream.URL,
		License: licensewrapper.LicenseWrapper{V1: &v1beta1.License{
			Spec: v1beta1.LicenseSpec{LicenseID: "license", LicenseType: "dev"},
		}},
	})

	require.NoError(t, SendInstanceData(clientset, store.GetStore()))
	require.True(t, rolloutAdvanced)
	require.NoError(t, updateErr)
	require.Empty(t, sent)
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
			InjectInstanceDataHeaders(request, getInteractiveInstanceData(store.GetStore(), clientset))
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

type rolloutTestTransport func(*http.Request) (*http.Response, error)

func (transport rolloutTestTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	return transport(r)
}

func TestRolloutCheckTimeouts(t *testing.T) {
	const namespace = "test-namespace"
	t.Setenv("IS_HELM_MANAGED", "true")
	t.Setenv("REPLICATED_POD_NAME", "sdk-pod")
	t.Setenv("REPLICATED_DEPLOYMENT_NAME", "sdk-deployment")

	previousStore := store.GetStore()
	t.Cleanup(func() { store.SetStore(previousStore) })
	store.InitInMemory(store.InitInMemoryStoreOptions{
		AppID:           "instance",
		ReplicatedID:    "cluster",
		Namespace:       namespace,
		ChannelID:       "channel",
		ChannelSequence: 42,
		License: licensewrapper.LicenseWrapper{V1: &v1beta1.License{
			Spec: v1beta1.LicenseSpec{LicenseID: "license", LicenseType: "dev"},
		}},
	})

	type lookup struct {
		deadline time.Time
		budget   time.Duration
		err      error
	}
	deploymentLookup := make(chan lookup, 1)
	podLookup := make(chan lookup, 1)
	simulatePodTimeout := false
	transport := rolloutTestTransport(func(request *http.Request) (*http.Response, error) {
		status, body := http.StatusOK, ""
		switch request.URL.Path {
		case "/version":
			body = `{"gitVersion":"v1.31.0"}`
		case "/api":
			body = `{"kind":"APIVersions","apiVersion":"v1","versions":[]}`
		case "/apis":
			body = `{"kind":"APIGroupList","apiVersion":"v1","groups":[]}`
		case "/api/v1/nodes":
			body = `{"kind":"NodeList","apiVersion":"v1","items":[]}`
		case "/apis/apps/v1/namespaces/test-namespace/deployments/sdk-deployment":
			deadline, _ := request.Context().Deadline()
			deploymentLookup <- lookup{deadline: deadline, budget: time.Until(deadline)}
			body = `{"kind":"Deployment","apiVersion":"apps/v1"}`
		case "/api/v1/namespaces/test-namespace/pods/sdk-pod":
			deadline, ok := request.Context().Deadline()
			if !ok {
				return nil, errors.New("missing pod lookup deadline")
			}
			if simulatePodTimeout {
				podLookup <- lookup{deadline: deadline, err: context.DeadlineExceeded}
				return nil, context.DeadlineExceeded
			}
			<-request.Context().Done()
			podLookup <- lookup{deadline: deadline, err: request.Context().Err()}
			return nil, request.Context().Err()
		default:
			status = http.StatusNotFound
			body = `{"kind":"Status","apiVersion":"v1","status":"Failure","reason":"NotFound","code":404}`
		}
		return &http.Response{
			StatusCode: status,
			Header:     http.Header{"Content-Type": {"application/json"}},
			Body:       io.NopCloser(strings.NewReader(body)),
		}, nil
	})

	clientset, err := kubernetes.NewForConfigAndClient(&rest.Config{Host: "http://127.0.0.1"}, &http.Client{Transport: transport})
	require.NoError(t, err)

	checkDeadline := func(t *testing.T, maxBudget time.Duration) time.Duration {
		t.Helper()
		require.Len(t, deploymentLookup, 1)
		require.Len(t, podLookup, 1)
		deployment, pod := <-deploymentLookup, <-podLookup
		require.False(t, deployment.deadline.IsZero())
		require.Positive(t, deployment.budget)
		require.LessOrEqual(t, deployment.budget, maxBudget)
		require.Equal(t, deployment.deadline, pod.deadline)
		require.ErrorIs(t, pod.err, context.DeadlineExceeded)
		return deployment.budget
	}

	t.Run("interactive timeout preserves instance identity", func(t *testing.T) {
		request := httptest.NewRequest(http.MethodPost, "/application/custom-metrics", nil)
		InjectInstanceDataHeaders(request, getInteractiveInstanceData(store.GetStore(), clientset))

		checkDeadline(t, 500*time.Millisecond)
		require.Equal(t, "instance", request.Header.Get("X-Replicated-InstanceID"))
		require.Equal(t, "cluster", request.Header.Get("X-Replicated-ClusterID"))
		require.Empty(t, request.Header.Values("X-Replicated-DownstreamChannelSequence"))
	})

	t.Run("scheduled timeout returns an error and releases the report lock", func(t *testing.T) {
		simulatePodTimeout = true
		require.ErrorIs(t, SendInstanceData(clientset, store.GetStore()), context.DeadlineExceeded)
		require.Greater(t, checkDeadline(t, 5*time.Second), 500*time.Millisecond)
		require.True(t, instanceDataMtx.TryLock())
		instanceDataMtx.Unlock()
	})
}
