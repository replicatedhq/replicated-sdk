package types

import (
	"encoding/base64"
	"encoding/json"

	"github.com/pkg/errors"
)

// MaxInstanceTagDataBytes is the size limit for the JSON representation before
// base64 encoding. Keep the limit well below the upstream request header budget
// so other instance and request headers have room.
const MaxInstanceTagDataBytes = 64 * 1024

type InstanceTagData struct {
	Force bool              `json:"force"`
	Tags  map[string]string `json:"tags"`
}

func (i InstanceTagData) IsEmpty() bool {
	return len(i.Tags) == 0
}

// ValidateSize checks the serialized size used for storage and reporting.
func (i InstanceTagData) ValidateSize() error {
	_, err := i.marshalWithSizeLimit()
	return err
}

func (i InstanceTagData) MarshalBase64() ([]byte, error) {
	b, err := i.marshalWithSizeLimit()
	if err != nil {
		return nil, err
	}
	return []byte(base64.StdEncoding.EncodeToString(b)), nil
}

func (i InstanceTagData) marshalWithSizeLimit() ([]byte, error) {
	b, err := json.Marshal(i)
	if err != nil {
		return nil, err
	}
	if len(b) > MaxInstanceTagDataBytes {
		return nil, errors.Errorf("instance tag data exceeds the %d-byte serialized JSON limit", MaxInstanceTagDataBytes)
	}
	return b, nil
}

func (i *InstanceTagData) UnmarshalBase64(bs []byte) error {
	b, err := base64.StdEncoding.DecodeString(string(bs))
	if err != nil {
		return errors.Wrap(err, "failed to decode instance-tag data base64")
	}

	if err := json.Unmarshal(b, &i); err != nil {
		return errors.Wrap(err, "failed to unmarshal json")
	}
	return nil
}
