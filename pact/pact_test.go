package pact

import (
	"os"
	"path"
	"testing"

	"github.com/pact-foundation/pact-go/v2/consumer"
	"github.com/pact-foundation/pact-go/v2/log"
)

func TestMain(m *testing.M) {
	// pact-go v2 routes pact logging through the standard library logger,
	// filtered by level; v1's dsl.Pact LogLevel field has no equivalent in
	// MockHTTPProviderConfig.
	if err := log.SetLogLevel("INFO"); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}

// newPact returns a V2 HTTP mock provider for the replicated-sdk/market-api
// pact. pact-go v2 removed the global dsl.Pact lifecycle (Setup/Verify/
// WritePact/Teardown): each interaction's ExecuteTest starts a mock server on
// an OS-assigned port, runs the given test function, verifies the expected
// interactions were exercised, merges the result into the pact file in
// ../pacts, and resets for the next test. The mock server's address is only
// known inside the ExecuteTest callback, so request endpoints must be built
// there from the MockServerConfig.
func newPact(t *testing.T) *consumer.V2HTTPMockProvider {
	t.Helper()

	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("failed to get working directory: %v", err)
	}

	pactDir := path.Join(dir, "..", "pacts")
	logDir := path.Join(dir, "..", "pact_logs")

	// The v2 FFI writes the pact file directly and, unlike the v1 Ruby mock
	// service, does not create missing directories; create them so a fresh
	// checkout can write its pact files.
	if err := os.MkdirAll(pactDir, 0755); err != nil {
		t.Fatalf("failed to create pact directory: %v", err)
	}
	if err := os.MkdirAll(logDir, 0755); err != nil {
		t.Fatalf("failed to create pact log directory: %v", err)
	}

	mockProvider, err := consumer.NewV2Pact(consumer.MockHTTPProviderConfig{
		Consumer: "replicated-sdk",
		Provider: "market-api",
		LogDir:   logDir,
		PactDir:  pactDir,
	})
	if err != nil {
		t.Fatalf("failed to create pact mock provider: %v", err)
	}
	return mockProvider
}
