package report

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/pkg/errors"
	licensewrapper "github.com/replicatedhq/kotskinds/pkg/licensewrapper"
	"github.com/replicatedhq/replicated-sdk/pkg/buildversion"
	"github.com/replicatedhq/replicated-sdk/pkg/helm"
	"github.com/replicatedhq/replicated-sdk/pkg/k8sutil"
	"github.com/replicatedhq/replicated-sdk/pkg/logger"
	meta "github.com/replicatedhq/replicated-sdk/pkg/meta"
	"github.com/replicatedhq/replicated-sdk/pkg/report/types"
	"github.com/replicatedhq/replicated-sdk/pkg/store"
	"github.com/replicatedhq/replicated-sdk/pkg/util"
	"k8s.io/client-go/kubernetes"
)

const (
	// Interactive SDK requests have a shorter budget for optional rollout checks.
	requestRolloutCheckTimeout = 500 * time.Millisecond
	// Scheduled reports verify the revision while holding the report mutex.
	sendRolloutCheckTimeout = 5 * time.Second
)

var instanceDataMtx sync.Mutex

func SendInstanceData(clientset kubernetes.Interface, sdkStore store.Store) error {
	wrapper := sdkStore.GetLicense()
	if util.IsDevEnv() && wrapper.GetLicenseType() != "dev" {
		// Do not send reports from our dev environment with a production license.
		return nil
	}

	// Keep instance reports in order, and verify the pod after any wait or data collection.
	instanceDataMtx.Lock()
	defer instanceDataMtx.Unlock()

	instanceData := getInstanceData(sdkStore, clientset)
	ctx, cancel := context.WithTimeout(context.Background(), sendRolloutCheckTimeout)
	current, err := isCurrentDeploymentPod(ctx, clientset, sdkStore.GetNamespace(), os.Getenv("REPLICATED_POD_NAME"))
	cancel()
	if err != nil {
		return errors.Wrap(err, "failed to check if can report")
	}
	if !current {
		return nil
	}

	defer time.Sleep(time.Second)
	if util.IsAirgap() {
		return SendAirgapInstanceData(clientset, sdkStore.GetNamespace(), wrapper.GetLicenseID(), instanceData)
	}

	return SendOnlineInstanceData(wrapper, instanceData)
}

func SendAirgapInstanceData(clientset kubernetes.Interface, namespace string, licenseID string, instanceData *types.InstanceData) error {
	event := InstanceReportEvent{
		ReportedAt:                time.Now().UTC().UnixMilli(),
		LicenseID:                 licenseID,
		InstanceID:                instanceData.InstanceID,
		ClusterID:                 instanceData.ClusterID,
		UserAgent:                 buildversion.GetUserAgent(),
		AppStatus:                 instanceData.AppStatus,
		K8sVersion:                instanceData.K8sVersion,
		K8sDistribution:           instanceData.K8sDistribution,
		DownstreamChannelID:       instanceData.ChannelID,
		DownstreamChannelName:     instanceData.ChannelName,
		DownstreamChannelSequence: instanceData.ChannelSequence,
		EmbeddedClusterID:         os.Getenv("EMBEDDED_CLUSTER_ID"),
		EmbeddedClusterVersion:    os.Getenv("EMBEDDED_CLUSTER_VERSION"),
	}

	if instanceData.ResourceStates != nil {
		marshalledRS, err := json.Marshal(instanceData.ResourceStates)
		if err != nil {
			return errors.Wrap(err, "failed to marshal resource states")
		}
		event.ResourceStates = string(marshalledRS)
	}

	marshalledTags, err := json.Marshal(instanceData.Tags)
	if err != nil {
		return errors.Wrap(err, "failed to marshal tags")
	}
	event.Tags = string(marshalledTags)

	report := &InstanceReport{
		Events: []InstanceReportEvent{event},
	}

	if err := AppendReport(clientset, namespace, report); err != nil {
		return errors.Wrap(err, "failed to append instance report")
	}

	return nil
}

func SendOnlineInstanceData(wrapper licensewrapper.LicenseWrapper, instanceData *types.InstanceData) error {
	// build the request body
	reqPayload := map[string]interface{}{}
	if err := InjectInstanceDataPayload(reqPayload, instanceData); err != nil {
		return errors.Wrap(err, "failed to inject instance data payload")
	}
	reqBody, err := json.Marshal(reqPayload)
	if err != nil {
		return errors.Wrap(err, "failed to marshal request payload")
	}

	// Get endpoint from store if available, otherwise fall back to license endpoint
	endpoint := store.GetStore().GetReplicatedAppEndpoint()
	if endpoint == "" {
		endpoint = wrapper.GetEndpoint()
	}

	postReq, err := util.NewRequest("POST", fmt.Sprintf("%s/kots_metrics/license_instance/info", endpoint), bytes.NewBuffer(reqBody))
	if err != nil {
		return errors.Wrap(err, "failed to create http request")
	}
	postReq.Header.Set("Authorization", fmt.Sprintf("Basic %s", base64.StdEncoding.EncodeToString([]byte(fmt.Sprintf("%s:%s", wrapper.GetLicenseID(), wrapper.GetLicenseID())))))
	postReq.Header.Set("Content-Type", "application/json")

	InjectInstanceDataHeaders(postReq, instanceData)

	resp, err := util.HttpClient().Do(postReq)
	if err != nil {
		return errors.Wrap(err, "failed to post request")
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		return errors.Errorf("Unexpected status code %d", resp.StatusCode)
	}

	return nil
}

func GetInstanceData(sdkStore store.Store) *types.InstanceData {
	clientset, err := k8sutil.GetClientset()
	if err != nil {
		logger.Debugf("failed to get clientset: %v", err)
		return getInteractiveInstanceData(sdkStore, nil)
	}

	return getInteractiveInstanceData(sdkStore, clientset)
}

func getInteractiveInstanceData(sdkStore store.Store, clientset kubernetes.Interface) *types.InstanceData {
	instanceData := getInstanceData(sdkStore, clientset)
	podName := os.Getenv("REPLICATED_POD_NAME")
	if instanceData.InstanceID == "" || !helm.IsHelmManaged() || podName == "" {
		return instanceData
	}

	// License and metrics requests keep their instance identity even when the pod
	// cannot verify that it should report the installed release.
	instanceData.OmitReleaseMetadata = true
	if clientset == nil {
		logger.Warnf("omitting SDK release metadata because no Kubernetes client is available for rollout verification")
		return instanceData
	}

	ctx, cancel := context.WithTimeout(context.Background(), requestRolloutCheckTimeout)
	defer cancel()
	current, err := isCurrentDeploymentPod(ctx, clientset, sdkStore.GetNamespace(), podName)
	if err != nil {
		logger.Warnf("omitting SDK release metadata because the pod revision could not be verified: %v", err)
	}
	instanceData.OmitReleaseMetadata = !current
	return instanceData
}

func getInstanceData(sdkStore store.Store, clientset kubernetes.Interface) *types.InstanceData {
	r := types.InstanceData{
		ClusterID:       sdkStore.GetReplicatedID(),
		InstanceID:      sdkStore.GetAppID(),
		ChannelID:       sdkStore.GetChannelID(),
		ChannelName:     sdkStore.GetChannelName(),
		ChannelSequence: sdkStore.GetChannelSequence(),
		AppStatus:       string(sdkStore.GetAppStatus().State),
		ResourceStates:  sdkStore.GetAppStatus().ResourceStates,
		RunningImages:   sdkStore.GetRunningImages(),
	}

	if clientset == nil {
		return &r
	}

	k8sVersion, err := k8sutil.GetK8sVersion(clientset)
	if err != nil {
		logger.Debugf("failed to get k8s version: %v", err)
	} else {
		r.K8sVersion = k8sVersion
	}

	if distribution := GetDistribution(clientset); distribution != types.UnknownDistribution {
		r.K8sDistribution = distribution.String()
	}

	namespace := sdkStore.GetNamespace()
	if tdata, err := meta.GetInstanceTag(context.TODO(), clientset, namespace); err != nil {
		logger.Debugf("failed to get instance tag data: %v", err)
	} else {
		r.Tags = *tdata
	}

	return &r
}
