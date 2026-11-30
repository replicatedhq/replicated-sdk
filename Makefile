include Makefile.build.mk

.PHONY: test-unit
# -race requires cgo, which Makefile.build.mk disables for release builds
test-unit:
	CGO_ENABLED=1 go test -v $(TEST_BUILDFLAGS) -race ./pkg/... ./cmd/...

# pact-go v2 runs its mock server in-process via the libpact_ffi native
# library (cgo), replacing pact-go v1's dependency on the Ruby
# pact-mock-service CLI. The library is provisioned by the pact-go CLI at
# the version pinned in go.mod, following the install flow documented in
# https://github.com/pact-foundation/pact-go#installation.
PACT_FFI_DIR ?= $(HOME)/.pact/lib
PACT_GO_VERSION = $(shell go list -m -f '{{.Version}}' github.com/pact-foundation/pact-go/v2)

.PHONY: get-pact-ffi
get-pact-ffi:
	@if [ ! -f "$(PACT_FFI_DIR)/libpact_ffi.so" ]; then \
		echo "Installing libpact_ffi (pact-go $(PACT_GO_VERSION)) into $(PACT_FFI_DIR)..."; \
		go run github.com/pact-foundation/pact-go/v2@$(PACT_GO_VERSION) install --libDir "$(PACT_FFI_DIR)"; \
	fi

.PHONY: test-pact
test-pact: get-pact-ffi
	@echo "Running Pact tests..."
	CGO_ENABLED=1 CGO_LDFLAGS="-L$(PACT_FFI_DIR) -Wl,-rpath,$(PACT_FFI_DIR)" go test -count=1 -v ./pact/...

.PHONY: test
test: test-unit test-pact

.PHONY: publish-pact
publish-pact:
	pact-broker publish ./pacts \
		--auto-detect-version-properties \
		--consumer-app-version ${PACT_VERSION} \
		--verbose

.PHONY: can-i-deploy
can-i-deploy:
	pact-broker can-i-deploy \
		--pacticipant replicated-sdk \
		--version ${PACT_VERSION} \
		--to-environment production \
		--verbose

.PHONY: record-release
record-release:
	pact-broker record-release \
		--pacticipant replicated-sdk \
		--version ${PACT_VERSION} \
		--environment staging \
		--verbose
	pact-broker record-release \
		--pacticipant replicated-sdk \
		--version ${PACT_VERSION} \
		--environment production \
		--verbose

.PHONY: build
build:
	go build ${LDFLAGS} ${GCFLAGS} -v -o bin/replicated $(BUILDFLAGS) ./cmd/replicated

.PHONY: fmt
fmt:
	go fmt ./pkg/... ./cmd/...

.PHONY: vet
vet:
	go vet $(BUILDFLAGS) ./pkg/... ./cmd/...

.PHONY: mock
mock:
	go install github.com/golang/mock/mockgen@v1.6.0
	mockgen -source=pkg/store/store_interface.go -destination=pkg/store/mock/mock_store.go

.PHONY: get-govulncheck
get-govulncheck:
	@command -v govulncheck >/dev/null 2>&1 || go install golang.org/x/vuln/cmd/govulncheck@latest

.PHONY: get-grype
get-grype:
	@command -v grype >/dev/null 2>&1 || curl -sSfL https://raw.githubusercontent.com/anchore/grype/main/install.sh | sh -s -- -b $(GOPATH)/bin

.PHONY: scan
scan: get-govulncheck get-grype
	govulncheck ./...
	grype db update
	grype dir:. \
		--only-fixed \
		--fail-on medium \
		-o template \
		-t .grype.tmpl

include Makefile.image.mk
