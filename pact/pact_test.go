package pact

import (
	"fmt"
	"os"
	"path"
	"testing"

	"github.com/pact-foundation/pact-go/v2/consumer"
	"github.com/pact-foundation/pact-go/v2/log"
)

func TestMain(m *testing.M) {
	dir, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to get working directory: %v\n", err)
		os.Exit(1)
	}

	pactDir := path.Join(dir, "..", "pacts")
	logDir := path.Join(dir, "..", "pact_logs")

	if err := os.MkdirAll(pactDir, 0o755); err != nil {
		fmt.Fprintf(os.Stderr, "failed to create pact dir: %v\n", err)
		os.Exit(1)
	}
	if err := os.MkdirAll(logDir, 0o755); err != nil {
		fmt.Fprintf(os.Stderr, "failed to create pact log dir: %v\n", err)
		os.Exit(1)
	}

	// pact-go v2 replaced the v1 Pact.LogLevel field with a package-level level.
	if err := log.SetLogLevel("DEBUG"); err != nil {
		fmt.Fprintf(os.Stderr, "failed to set pact log level: %v\n", err)
		os.Exit(1)
	}

	os.Exit(m.Run())
}

// createPact returns a fresh V2 HTTP mock provider for a single test.
// pact-go v2 has no global Setup/Verify/Teardown lifecycle: each test
// registers its interactions and runs them via ExecuteTest, which verifies
// the interactions against the mock server and merges them into the pact
// file for the replicated-sdk/market-api pair in ../pacts.
func createPact() *consumer.V2HTTPMockProvider {
	dir, err := os.Getwd()
	if err != nil {
		panic(fmt.Sprintf("failed to get working directory: %v", err))
	}

	pactDir := path.Join(dir, "..", "pacts")
	logDir := path.Join(dir, "..", "pact_logs")

	p, err := consumer.NewV2Pact(consumer.MockHTTPProviderConfig{
		Consumer: "replicated-sdk",
		Provider: "market-api",
		Host:     "127.0.0.1",
		LogDir:   logDir,
		PactDir:  pactDir,
	})
	if err != nil {
		panic(fmt.Sprintf("failed to create pact mock provider: %v", err))
	}

	return p
}
