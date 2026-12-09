package upstream

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"strconv"

	"github.com/pkg/errors"
	licensewrapper "github.com/replicatedhq/kotskinds/pkg/licensewrapper"
	"github.com/replicatedhq/replicated-sdk/pkg/report"
	"github.com/replicatedhq/replicated-sdk/pkg/store"
	types "github.com/replicatedhq/replicated-sdk/pkg/upstream/types"
	"github.com/replicatedhq/replicated-sdk/pkg/util"
)

func GetUpdates(sdkStore store.Store, wrapper licensewrapper.LicenseWrapper, currentCursor types.ReplicatedCursor) ([]types.ChannelRelease, error) {
	endpoint := sdkStore.GetReplicatedAppEndpoint()
	if endpoint == "" {
		endpoint = wrapper.GetEndpoint()
	}

	u, err := url.Parse(endpoint)
	if err != nil {
		return nil, errors.Wrap(err, "failed to parse endpoint")
	}

	hostname := u.Hostname()
	if u.Port() != "" {
		hostname = fmt.Sprintf("%s:%s", u.Hostname(), u.Port())
	}

	// build the request url query params
	channelSequenceStr := fmt.Sprintf("%d", currentCursor.ChannelSequence)
	if currentCursor.ChannelID != wrapper.GetChannelID() {
		// channel has changed, so we need to reset the channel sequence
		channelSequenceStr = ""
	}

	urlValues := url.Values{}
	urlValues.Set("channelSequence", channelSequenceStr)
	urlValues.Add("licenseSequence", fmt.Sprintf("%d", wrapper.GetLicenseSequence()))
	urlValues.Add("isSemverSupported", "true")
	urlValues.Add("sortOrder", "desc")

	url := fmt.Sprintf("%s://%s/release/%s/pending?%s", u.Scheme, hostname, wrapper.GetAppSlug(), urlValues.Encode())

	instanceData := report.GetInstanceData(sdkStore)

	// build the request body
	reqPayload := map[string]interface{}{}
	if err := report.InjectInstanceDataPayload(reqPayload, instanceData); err != nil {
		return nil, errors.Wrap(err, "failed to inject instance data payload")
	}
	reqBody, err := json.Marshal(reqPayload)
	if err != nil {
		return nil, errors.Wrap(err, "failed to marshal request payload")
	}

	req, err := util.NewRequest("POST", url, bytes.NewBuffer(reqBody))
	if err != nil {
		return nil, errors.Wrap(err, "failed to call newrequest")
	}
	req.Header.Set("Authorization", fmt.Sprintf("Basic %s", base64.StdEncoding.EncodeToString([]byte(fmt.Sprintf("%s:%s", wrapper.GetLicenseID(), wrapper.GetLicenseID())))))
	req.Header.Set("Content-Type", "application/json")

	if instanceData.OmitReleaseMetadata {
		// Include the sequence used for semver filtering in the header budget.
		req.Header.Set("X-Replicated-DownstreamChannelSequence", strconv.FormatInt(instanceData.ChannelSequence, 10))
	}
	report.InjectInstanceDataHeaders(req, instanceData)
	if instanceData.OmitReleaseMetadata {
		// Without an instance ID the endpoint skips its reporting side effect.
		req.Header.Del("X-Replicated-InstanceID")
	}

	resp, err := util.HttpClient().Do(req)
	if err != nil {
		return nil, errors.Wrap(err, "failed to execute get request")
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, errors.Wrap(err, "failed to read response body")
	}

	if resp.StatusCode >= 400 {
		if len(body) > 0 {
			return nil, util.ActionableError{Message: string(body)}
		}
		return nil, errors.Errorf("unexpected result from get request: %d", resp.StatusCode)
	}

	var channelReleases struct {
		ChannelReleases []types.ChannelRelease `json:"channelReleases"`
	}
	if err := json.Unmarshal(body, &channelReleases); err != nil {
		return nil, errors.Wrap(err, "failed to unmarshal response")
	}

	return channelReleases.ChannelReleases, nil
}
