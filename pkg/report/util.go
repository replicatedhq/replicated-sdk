package report

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"strconv"

	"github.com/pkg/errors"
	"github.com/replicatedhq/replicated-sdk/pkg/logger"
	"github.com/replicatedhq/replicated-sdk/pkg/report/types"
	"github.com/replicatedhq/replicated-sdk/pkg/util"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

const (
	instanceTagDataHeader = "X-Replicated-InstanceTagData"
	upstreamHeaderLimit   = 128 * 1024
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

	if req.Header.Get(instanceTagDataHeader) != "" && requestHeaderListSize(req) > upstreamHeaderLimit {
		req.Header.Del(instanceTagDataHeader)
		logger.Warnf("omitting instance tags to stay within the %d-byte upstream request header limit", upstreamHeaderLimit)
	}
}

func requestHeaderListSize(req *http.Request) int {
	authority := req.Host
	if authority == "" {
		authority = req.URL.Host
	}
	size := headerFieldSize(":authority", authority) +
		headerFieldSize(":method", req.Method) +
		headerFieldSize(":path", req.URL.RequestURI()) +
		headerFieldSize(":scheme", req.URL.Scheme)

	for name, values := range req.Header {
		for _, value := range values {
			size += headerFieldSize(name, value)
		}
	}

	// Include headers that Go's transport can add when sending the request.
	if req.ContentLength >= 0 {
		size += headerFieldSize("content-length", strconv.FormatInt(req.ContentLength, 10))
	}
	if req.Header.Get("Accept-Encoding") == "" {
		size += headerFieldSize("accept-encoding", "gzip")
	}
	if _, ok := req.Header["User-Agent"]; !ok {
		size += headerFieldSize("user-agent", "Go-http-client/2.0")
	}

	return size
}

func headerFieldSize(name, value string) int {
	// HTTP/2 accounts for the uncompressed name and value plus 32 bytes per field.
	return len(name) + len(value) + 32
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
			logger.Warnf("omitting instance tags from the request: %v", err)
		} else {
			headers[instanceTagDataHeader] = string(b64)
		}
	}

	return headers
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
