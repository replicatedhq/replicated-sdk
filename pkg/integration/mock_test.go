package integration

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"reflect"
	"testing"

	"github.com/pmezard/go-difflib/difflib"
	integrationtypes "github.com/replicatedhq/replicated-sdk/pkg/integration/types"
	"github.com/replicatedhq/replicated-sdk/pkg/store"
	"github.com/replicatedhq/replicated-sdk/pkg/util"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/kubernetes/fake"
)

//go:embed data/test_mock_data_v1.yaml
var testMockDataV1YAML []byte

//go:embed data/test_mock_data_v2.yaml
var testMockDataV2YAML []byte

func TestMock_GetMockData(t *testing.T) {
	defaultMockData, err := GetDefaultMockData(context.Background())
	require.NoError(t, err)

	testMockDataV1, err := GetTestMockData(testMockDataV1YAML)
	require.NoError(t, err)

	testMockDataV2, err := GetTestMockData(testMockDataV2YAML)
	require.NoError(t, err)

	type fields struct {
		clientset kubernetes.Interface
		namespace string
	}
	tests := []struct {
		name    string
		fields  fields
		want    integrationtypes.MockData
		wantErr bool
	}{
		{
			name: "default current release",
			fields: fields{
				clientset: fake.NewSimpleClientset(),
				namespace: "default",
			},
			want:    defaultMockData,
			wantErr: false,
		},
		{
			name: "custom v1 mock data current release",
			fields: fields{
				clientset: fake.NewSimpleClientset(&corev1.SecretList{
					TypeMeta: metav1.TypeMeta{},
					ListMeta: metav1.ListMeta{},
					Items: []corev1.Secret{{
						TypeMeta: metav1.TypeMeta{},
						ObjectMeta: metav1.ObjectMeta{
							Name:      util.GetReplicatedSecretName(),
							Namespace: "default",
						},
						Data: map[string][]byte{
							integrationMockDataKey: []byte(testMockDataV1YAML),
						},
					}},
				}),
				namespace: "default",
			},
			want:    testMockDataV1,
			wantErr: false,
		},
		{
			name: "custom v2 mock data current release",
			fields: fields{
				clientset: fake.NewSimpleClientset(&corev1.SecretList{
					TypeMeta: metav1.TypeMeta{},
					ListMeta: metav1.ListMeta{},
					Items: []corev1.Secret{{
						TypeMeta: metav1.TypeMeta{},
						ObjectMeta: metav1.ObjectMeta{
							Name:      util.GetReplicatedSecretName(),
							Namespace: "default",
						},
						Data: map[string][]byte{
							integrationMockDataKey: []byte(testMockDataV2YAML),
						},
					}},
				}),
				namespace: "default",
			},
			want:    testMockDataV2,
			wantErr: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := GetMockData(context.Background(), tt.fields.clientset, tt.fields.namespace)
			if (err != nil) != tt.wantErr {
				t.Errorf("GetMockData() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if !reflect.DeepEqual(tt.want, got) {
				t.Errorf("GetMockData() \n\n%s", fmtJSONDiff(got, tt.want))
			}
		})
	}
}

func TestMock_SetMockData(t *testing.T) {
	testMockDataV1, err := GetTestMockData(testMockDataV1YAML)
	require.NoError(t, err)

	testMockDataV2, err := GetTestMockData(testMockDataV2YAML)
	require.NoError(t, err)

	type fields struct {
		clientset kubernetes.Interface
		namespace string
	}
	type args struct {
		mockData integrationtypes.MockData
	}
	tests := []struct {
		name     string
		fields   fields
		args     args
		validate func(t *testing.T, got integrationtypes.MockData)
	}{
		{
			name: "updates the replicated secret with the mock data v1",
			fields: fields{
				clientset: fake.NewSimpleClientset(&corev1.SecretList{
					TypeMeta: metav1.TypeMeta{},
					ListMeta: metav1.ListMeta{},
					Items: []corev1.Secret{{
						TypeMeta: metav1.TypeMeta{},
						ObjectMeta: metav1.ObjectMeta{
							Name:      util.GetReplicatedSecretName(),
							Namespace: "default",
						},
						Data: map[string][]byte{},
					}},
				}),
				namespace: "default",
			},
			args: args{
				mockData: testMockDataV1,
			},
			validate: func(t *testing.T, got integrationtypes.MockData) {
				gotV1, ok := got.(*integrationtypes.MockDataV1)
				if !ok {
					t.Errorf("SetMockData() expected type %T, got %T", &integrationtypes.MockDataV1{}, got)
				}
				require.True(t, ok)
				if !reflect.DeepEqual(testMockDataV1, gotV1) {
					t.Errorf("SetMockData() \n\n%q", fmtJSONDiff(gotV1, testMockDataV1))
				}
			},
		},
		{
			name: "updates the replicated secret with the mock data v2",
			fields: fields{
				clientset: fake.NewSimpleClientset(&corev1.SecretList{
					TypeMeta: metav1.TypeMeta{},
					ListMeta: metav1.ListMeta{},
					Items: []corev1.Secret{{
						TypeMeta: metav1.TypeMeta{},
						ObjectMeta: metav1.ObjectMeta{
							Name:      util.GetReplicatedSecretName(),
							Namespace: "default",
						},
						Data: map[string][]byte{},
					}},
				}),
				namespace: "default",
			},
			args: args{
				mockData: testMockDataV2,
			},
			validate: func(t *testing.T, got integrationtypes.MockData) {
				gotV2, ok := got.(*integrationtypes.MockDataV2)
				if !ok {
					t.Errorf("SetMockData() expected type %T, got %T", &integrationtypes.MockDataV2{}, got)
				}
				require.True(t, ok)
				if !reflect.DeepEqual(testMockDataV2, gotV2) {
					t.Errorf("SetMockData() \n\n%q", fmtJSONDiff(gotV2, testMockDataV2))
				}
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := SetMockData(context.Background(), tt.fields.clientset, tt.fields.namespace, tt.args.mockData)

			secret, err := tt.fields.clientset.CoreV1().Secrets(tt.fields.namespace).Get(context.Background(), util.GetReplicatedSecretName(), metav1.GetOptions{})
			require.NoError(t, err)

			got, err := UnmarshalYAML(secret.Data[integrationMockDataKey])
			require.NoError(t, err)

			tt.validate(t, got)
		})
	}
}

func TestMock_SetMockData_ReadOnlyMode(t *testing.T) {
	req := require.New(t)

	store.InitInMemory(store.InitInMemoryStoreOptions{
		ReadOnlyMode: true,
	})
	defer store.SetStore(nil)

	clientset := fake.NewSimpleClientset()

	mockData := &integrationtypes.MockDataV1{}
	err := SetMockData(context.Background(), clientset, "test-ns", mockData)
	req.Error(err)
	req.Contains(err.Error(), "read-only mode")
}

func GetTestMockData(b []byte) (integrationtypes.MockData, error) {
	testMockData, err := UnmarshalYAML(b)
	if err != nil {
		return nil, err
	}
	return testMockData, nil
}

func TestMock_UnmarshalYAML_YamlV2Compatibility(t *testing.T) {
	req := require.New(t)

	t.Run("duplicate mapping keys resolve with last-value-wins", func(t *testing.T) {
		// Stored blobs were written by yaml.v2, which silently resolved
		// duplicate mapping keys with last-value-wins semantics. yaml.v3
		// rejects duplicate keys; UnmarshalYAML must keep reading blobs
		// written by older SDK versions.
		b := []byte(`version: v2
appStatus:
  state: superseded
  state: ready
helmChartURL: oci://registry.replicated.com/first
helmChartURL: oci://registry.replicated.com/last
`)
		mockData, err := UnmarshalYAML(b)
		req.NoError(err)
		v2, ok := mockData.(*integrationtypes.MockDataV2)
		req.True(ok)
		req.Equal("ready", string(v2.AppStatus.State))
		req.Equal("oci://registry.replicated.com/last", v2.HelmChartURL)
	})

	t.Run("yaml 1.1 bool scalars do not break decoding", func(t *testing.T) {
		// yaml.v2 resolved y/yes/on as booleans; yaml.v3 resolves them as
		// strings for untyped targets and applies its YAML 1.1 bool
		// compatibility shim only to typed bool fields. The mock data types
		// have no bool fields, so such scalars must not make decoding fail.
		b := []byte("version: v2\nenabled: yes\nflag: no\nappStatus:\n  state: ready\n")
		mockData, err := UnmarshalYAML(b)
		req.NoError(err)
		req.Equal("v2", mockData.GetVersion())
	})
}

func TestMock_DefaultMockDataParsesUnderYamlV3(t *testing.T) {
	// GetDefaultMockData serves every integration-mode endpoint; the
	// embedded fixture must unmarshal under plain (strict) yaml.v3, i.e.
	// contain no v2-only constructs such as duplicate keys or recursive
	// aliases.
	req := require.New(t)

	mockData := &integrationtypes.MockDataV2{}
	req.NoError(yaml.Unmarshal(defaultMockDataYAML, mockData))
	req.Equal("v2", mockData.Version)
	req.NotEmpty(mockData.HelmChartURL)
	req.Equal("ready", string(mockData.AppStatus.State))
	req.NotEmpty(mockData.AppStatus.ResourceStates)
}

func TestMock_SetMockData_KeepsStoredBytesWhenDataUnchanged(t *testing.T) {
	// The yaml.v2 -> yaml.v3 upgrade must not rewrite a secret whose mock
	// data did not change: SetMockData skips the update when the stored
	// bytes decode to the same data, so bytes (and the secret's
	// resourceVersion) are preserved across the SDK upgrade.
	req := require.New(t)

	legacyBytes := testMockDataV2YAML
	mockData, err := GetTestMockData(legacyBytes)
	req.NoError(err)

	clientset := fake.NewSimpleClientset(&corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name:      util.GetReplicatedSecretName(),
			Namespace: "default",
		},
		Data: map[string][]byte{
			integrationMockDataKey: legacyBytes,
		},
	})

	req.NoError(SetMockData(context.Background(), clientset, "default", mockData))

	secret, err := clientset.CoreV1().Secrets("default").Get(context.Background(), util.GetReplicatedSecretName(), metav1.GetOptions{})
	req.NoError(err)
	req.Equal(legacyBytes, secret.Data[integrationMockDataKey])
}

func TestMock_SetMockData_RewritesWhenDataChanges(t *testing.T) {
	req := require.New(t)

	legacyBytes := testMockDataV2YAML
	mockData, err := GetTestMockData(legacyBytes)
	req.NoError(err)
	mockData.(*integrationtypes.MockDataV2).HelmChartURL = "oci://registry.replicated.com/changed"

	clientset := fake.NewSimpleClientset(&corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name:      util.GetReplicatedSecretName(),
			Namespace: "default",
		},
		Data: map[string][]byte{
			integrationMockDataKey: legacyBytes,
		},
	})

	req.NoError(SetMockData(context.Background(), clientset, "default", mockData))

	secret, err := clientset.CoreV1().Secrets("default").Get(context.Background(), util.GetReplicatedSecretName(), metav1.GetOptions{})
	req.NoError(err)
	newBytes := secret.Data[integrationMockDataKey]
	req.NotEqual(legacyBytes, newBytes)

	got, err := UnmarshalYAML(newBytes)
	req.NoError(err)
	gotV2, ok := got.(*integrationtypes.MockDataV2)
	req.True(ok)
	req.Equal("oci://registry.replicated.com/changed", gotV2.HelmChartURL)
	req.Equal("ready", string(gotV2.AppStatus.State))
	req.NotEmpty(gotV2.AppStatus.ResourceStates)

	// the rewritten bytes keep yaml.v2-style 2-space mapping indentation
	// (yaml.v3 defaults to 4 spaces)
	req.Contains(string(newBytes), "\n  state: ready")
	req.NotContains(string(newBytes), "\n    state: ready")
}

func fmtJSONDiff(got, want interface{}) string {
	a, _ := json.MarshalIndent(got, "", "  ")
	b, _ := json.MarshalIndent(want, "", "  ")
	diff := difflib.UnifiedDiff{
		A:        difflib.SplitLines(string(a)),
		B:        difflib.SplitLines(string(b)),
		FromFile: "Got",
		ToFile:   "Want",
		Context:  1,
	}
	diffStr, _ := difflib.GetUnifiedDiffString(diff)
	return fmt.Sprintf("got:\n%s \n\nwant:\n%s \n\ndiff:\n%s", a, b, diffStr)
}
