package config

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParseReplicatedConfig_Yaml11BoolScalars(t *testing.T) {
	// config.yaml blobs may carry YAML 1.1 boolean scalars (y/yes/on/off),
	// which yaml.v2 resolved to bools. yaml.v3 keeps the same behavior for
	// typed bool fields via its YAML 1.1 compatibility shim, so decoding
	// these scalars must neither error nor flip the field values.
	req := require.New(t)

	rc, err := ParseReplicatedConfig([]byte("readOnlyMode: yes\nreportAllImages: on\n"))
	req.NoError(err)
	req.True(rc.ReadOnlyMode)
	req.True(rc.ReportAllImages)

	rc, err = ParseReplicatedConfig([]byte("readOnlyMode: off\nreportAllImages: no\n"))
	req.NoError(err)
	req.False(rc.ReadOnlyMode)
	req.False(rc.ReportAllImages)
}

func TestParseReplicatedConfig_ReadOnlyMode(t *testing.T) {
	tests := []struct {
		name     string
		config   string
		expected bool
	}{
		{
			name:     "readOnlyMode true",
			config:   "readOnlyMode: true",
			expected: true,
		},
		{
			name:     "readOnlyMode false",
			config:   "readOnlyMode: false",
			expected: false,
		},
		{
			name:     "readOnlyMode not set defaults to false",
			config:   "appName: test-app",
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := require.New(t)
			rc, err := ParseReplicatedConfig([]byte(tt.config))
			req.NoError(err)
			req.Equal(tt.expected, rc.ReadOnlyMode)
		})
	}
}
