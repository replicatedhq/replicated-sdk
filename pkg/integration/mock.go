package integration

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"reflect"

	"github.com/pkg/errors"
	"github.com/replicatedhq/replicated-sdk/pkg/integration/types"
	"github.com/replicatedhq/replicated-sdk/pkg/store"
	"github.com/replicatedhq/replicated-sdk/pkg/util"
	"gopkg.in/yaml.v3"
	kuberneteserrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

var (
	//go:embed data/default_mock_data.yaml
	defaultMockDataYAML []byte
)

func GetMockData(ctx context.Context, clientset kubernetes.Interface, namespace string) (types.MockData, error) {
	replicatedSecretLock.Lock()
	defer replicatedSecretLock.Unlock()

	secret, err := clientset.CoreV1().Secrets(namespace).Get(ctx, util.GetReplicatedSecretName(), metav1.GetOptions{})
	if err != nil && !kuberneteserrors.IsNotFound(err) {
		return nil, errors.Wrap(err, "failed to get replicated secret")
	}
	if err == nil {
		b := secret.Data[integrationMockDataKey]
		if len(b) != 0 {
			mockData, err := UnmarshalYAML(b)
			if err != nil {
				return nil, errors.Wrap(err, "failed to unmarshal mock data")
			}
			return mockData, nil
		}
	}

	return GetDefaultMockData(ctx)
}

func GetDefaultMockData(ctx context.Context) (types.MockData, error) {
	mockData, err := UnmarshalYAML(defaultMockDataYAML)
	if err != nil {
		return nil, errors.Wrap(err, "failed to unmarshal default mock data")
	}
	return mockData, nil
}

func SetMockData(ctx context.Context, clientset kubernetes.Interface, namespace string, mockData types.MockData) error {
	if store.GetStore().GetReadOnlyMode() {
		return errors.New("mock data updates are unavailable in read-only mode")
	}

	replicatedSecretLock.Lock()
	defer replicatedSecretLock.Unlock()

	b, err := marshalMockDataYAML(mockData)
	if err != nil {
		return errors.Wrap(err, "failed to marshal mock data")
	}

	secret, err := clientset.CoreV1().Secrets(namespace).Get(ctx, util.GetReplicatedSecretName(), metav1.GetOptions{})
	if err != nil {
		return errors.Wrap(err, "failed to get replicated secret")
	}

	if secret.Data == nil {
		secret.Data = map[string][]byte{}
	}

	// Keep the stored bytes when the mock data has not changed so that the
	// yaml.v2 -> yaml.v3 upgrade does not rewrite the secret (and bump its
	// resourceVersion) for identical data. Legacy bytes are replaced only
	// when the mock data actually changes.
	if existing := secret.Data[integrationMockDataKey]; len(existing) != 0 {
		if existingMockData, err := UnmarshalYAML(existing); err == nil && reflect.DeepEqual(existingMockData, mockData) {
			return nil
		}
	}

	secret.Data[integrationMockDataKey] = b
	_, err = clientset.CoreV1().Secrets(namespace).Update(ctx, secret, metav1.UpdateOptions{})
	if err != nil {
		return errors.Wrap(err, "failed to update replicated secret")
	}

	return nil
}

func UnmarshalJSON(b []byte) (types.MockData, error) {
	version := types.MockDataVersion{}
	err := json.Unmarshal(b, &version)
	if err != nil {
		return nil, errors.Wrap(err, "failed to unmarshal mock data version")
	}

	switch version.Version {
	case "v1", "":
		mockData := &types.MockDataV1{}
		err = json.Unmarshal(b, &mockData)
		if err != nil {
			return nil, errors.Wrap(err, "failed to unmarshal mock data v1")
		}
		return mockData, nil
	case "v2":
		mockData := &types.MockDataV2{}
		err = json.Unmarshal(b, &mockData)
		if err != nil {
			return nil, errors.Wrap(err, "failed to unmarshal mock data v2")
		}
		return mockData, nil
	default:
		return nil, errors.Errorf("unknown mock data version: %s", version.Version)
	}
}

// marshalMockDataYAML encodes mock data with the 2-space indentation that
// yaml.v2 used, keeping stored blobs as close as possible to the format
// written by older SDK versions (yaml.v3 defaults to 4-space indentation).
func marshalMockDataYAML(mockData types.MockData) ([]byte, error) {
	var buf bytes.Buffer
	encoder := yaml.NewEncoder(&buf)
	encoder.SetIndent(2)
	if err := encoder.Encode(mockData); err != nil {
		_ = encoder.Close()
		return nil, err
	}
	if err := encoder.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func UnmarshalYAML(b []byte) (types.MockData, error) {
	// Parse into a yaml.Node and drop duplicate mapping keys before decoding:
	// yaml.v3 rejects duplicate keys, while yaml.v2 (which wrote existing
	// stored blobs) resolved them with last-value-wins semantics.
	var node yaml.Node
	if err := yaml.Unmarshal(b, &node); err != nil {
		return nil, errors.Wrap(err, "failed to unmarshal mock data version")
	}
	dedupeMappingKeys(&node)

	decode := func(out interface{}) error {
		if len(node.Content) == 0 {
			// empty or comments-only document; leave out unchanged
			return nil
		}
		return node.Content[0].Decode(out)
	}

	version := types.MockDataVersion{}
	if err := decode(&version); err != nil {
		return nil, errors.Wrap(err, "failed to unmarshal mock data version")
	}

	switch version.Version {
	case "v1", "":
		mockData := &types.MockDataV1{}
		if err := decode(mockData); err != nil {
			return nil, errors.Wrap(err, "failed to unmarshal mock data v1")
		}
		return mockData, nil
	case "v2":
		mockData := &types.MockDataV2{}
		if err := decode(mockData); err != nil {
			return nil, errors.Wrap(err, "failed to unmarshal mock data v2")
		}
		return mockData, nil
	default:
		return nil, errors.Errorf("unknown mock data version: %s", version.Version)
	}
}

// dedupeMappingKeys removes duplicate mapping keys from n and its children,
// keeping the last occurrence of each key. yaml.v2 silently resolved
// duplicate keys with last-value-wins semantics; yaml.v3 rejects them, so
// this restores v2 compatibility for documents written by older SDK
// versions.
func dedupeMappingKeys(n *yaml.Node) {
	if n == nil {
		return
	}
	if n.Kind == yaml.MappingNode && len(n.Content) > 1 {
		// mirror yaml.v3's duplicate detection, which considers two keys
		// equal only when their kind and value both match
		type mapKey struct {
			kind  yaml.Kind
			value string
		}
		lastForKey := make(map[mapKey]int, len(n.Content)/2)
		for i := 0; i+1 < len(n.Content); i += 2 {
			lastForKey[mapKey{n.Content[i].Kind, n.Content[i].Value}] = i
		}
		kept := make([]*yaml.Node, 0, len(n.Content))
		for i := 0; i+1 < len(n.Content); i += 2 {
			if lastForKey[mapKey{n.Content[i].Kind, n.Content[i].Value}] != i {
				continue // superseded by a later duplicate
			}
			kept = append(kept, n.Content[i], n.Content[i+1])
		}
		n.Content = kept
	}
	for _, child := range n.Content {
		dedupeMappingKeys(child)
	}
}
