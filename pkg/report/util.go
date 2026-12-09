package report

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"strconv"

	"github.com/pkg/errors"
	licensewrapper "github.com/replicatedhq/kotskinds/pkg/licensewrapper"
	"github.com/replicatedhq/replicated-sdk/pkg/logger"
	"github.com/replicatedhq/replicated-sdk/pkg/report/types"
	"github.com/replicatedhq/replicated-sdk/pkg/util"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

func InjectInstanceDataPayload(reqPayload map[string]interface{}, instanceData *types.InstanceData) error {
	payload, err := GetInstanceDataPayload(instanceData)
	if err != nil {
		return errors.Wrap(err, "failed to get instance data payload")
	}

	for key, value := range payload {
		reqPayload[key] = value
	}

	return nil
}

func GetInstanceDataPayload(instanceData *types.InstanceData) (map[string]interface{}, error) {
	payload := make(map[string]interface{})

	if instanceData == nil {
		return payload, nil
	}

	// only include resource states if they have been initialized
	if instanceData.ResourceStates != nil {
		marshalledRS, err := json.Marshal(instanceData.ResourceStates)
		if err != nil {
			return nil, errors.Wrap(err, "failed to marshal resource states")
		}
		payload["resource_states"] = string(marshalledRS)
	}

	if instanceData.RunningImages != nil {
		nonEmpty := false
		for _, shas := range instanceData.RunningImages {
			if len(shas) > 0 {
				nonEmpty = true
				break
			}
		}
		if nonEmpty {
			payload["running_images"] = instanceData.RunningImages
		}
	}

	return payload, nil
}

func InjectInstanceDataHeaders(req *http.Request, instanceData *types.InstanceData) {
	headers := GetInstanceDataHeaders(instanceData)

	for key, value := range headers {
		req.Header.Set(key, value)
	}
}

func GetInstanceDataHeaders(instanceData *types.InstanceData) map[string]string {
	headers := make(map[string]string)

	if instanceData == nil {
		return headers
	}

	headers["X-Replicated-K8sVersion"] = instanceData.K8sVersion
	headers["X-Replicated-ClusterID"] = instanceData.ClusterID
	headers["X-Replicated-InstanceID"] = instanceData.InstanceID

	// only include app status related information if it's been initialized
	if instanceData.AppStatus != "" {
		headers["X-Replicated-AppStatus"] = instanceData.AppStatus
	}

	if !instanceData.OmitReleaseMetadata {
		if instanceData.ChannelID != "" {
			headers["X-Replicated-DownstreamChannelID"] = instanceData.ChannelID
		} else if instanceData.ChannelName != "" {
			headers["X-Replicated-DownstreamChannelName"] = instanceData.ChannelName
		}

		headers["X-Replicated-DownstreamChannelSequence"] = strconv.FormatInt(instanceData.ChannelSequence, 10)
	}

	if instanceData.K8sDistribution != "" {
		headers["X-Replicated-K8sDistribution"] = instanceData.K8sDistribution
	}

	if ecID := os.Getenv("EMBEDDED_CLUSTER_ID"); ecID != "" {
		headers["X-Replicated-EmbeddedClusterID"] = ecID
	}
	if ecVersion := os.Getenv("EMBEDDED_CLUSTER_VERSION"); ecVersion != "" {
		headers["X-Replicated-EmbeddedClusterVersion"] = ecVersion
	}

	if !instanceData.Tags.IsEmpty() {
		b64, err := instanceData.Tags.MarshalBase64()
		if err != nil {
			logger.Errorf("Failed to base64 encode instance tags into headers: %v: %v", instanceData.Tags, err)
		} else {
			headers["X-Replicated-InstanceTagData"] = string(b64)
		}
	}

	return headers
}

func canReport(clientset kubernetes.Interface, namespace string, wrapper licensewrapper.LicenseWrapper) (bool, error) {
	if util.IsDevEnv() && wrapper.GetLicenseType() != "dev" {
		// don't send reports from our dev env to our production services even if this is a production license
		return false, nil
	}

	return isCurrentDeploymentPod(context.Background(), clientset, namespace, os.Getenv("REPLICATED_POD_NAME"))
}

func isCurrentDeploymentPod(ctx context.Context, clientset kubernetes.Interface, namespace, podName string) (bool, error) {
	deployment, err := clientset.AppsV1().Deployments(namespace).Get(ctx, util.GetReplicatedDeploymentName(), metav1.GetOptions{})
	if err != nil {
		return false, errors.Wrap(err, "failed to get replicated deployment")
	}

	pod, err := clientset.CoreV1().Pods(namespace).Get(ctx, podName, metav1.GetOptions{})
	if err != nil {
		return false, errors.Wrap(err, "failed to get replicated pod")
	}

	// Helm updates the Deployment template before its controller updates the revision.
	// A changed SDK config checksum already identifies the pod's config as superseded.
	const configChecksum = "checksum/replicated-secret"
	if want := deployment.Spec.Template.Annotations[configChecksum]; want != "" && pod.Annotations[configChecksum] != want {
		return false, nil
	}

	var podRevision int
	for _, owner := range pod.ObjectMeta.OwnerReferences {
		if owner.APIVersion != "apps/v1" || owner.Kind != "ReplicaSet" {
			continue
		}

		replicaSet, err := clientset.AppsV1().ReplicaSets(namespace).Get(ctx, owner.Name, metav1.GetOptions{})
		if err != nil {
			return false, errors.Wrapf(err, "failed to get replicaset %s", owner.Name)
		}

		revision, ok := replicaSet.Annotations["deployment.kubernetes.io/revision"]
		if !ok {
			continue
		}

		parsed, err := strconv.Atoi(revision)
		if err != nil {
			return false, errors.Wrapf(err, "failed to parse revision annotation for replicaset %s", replicaSet.Name)
		}
		podRevision = parsed
	}

	var deploymentRevision int
	if drv, ok := deployment.Annotations["deployment.kubernetes.io/revision"]; ok {
		parsed, err := strconv.Atoi(drv)
		if err != nil {
			return false, errors.Wrap(err, "failed to parse revision annotation for deployment")
		}
		deploymentRevision = parsed
	}

	if podRevision != deploymentRevision {
		// don't report from sdk instances that are not associated with the current deployment revision.
		// this can happen when a rolling update of the replicated deployment is in progress and the pod is terminating.
		logger.Infof("not reporting from sdk instance with deployment revision (%d) because a newer deployment revision (%d) was found", podRevision, deploymentRevision)
		return false, nil
	}

	return true, nil
}
