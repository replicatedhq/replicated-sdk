include Makefile.build.mk

.PHONY: test-unit
# -race requires cgo, which Makefile.build.mk disables for release builds
test-unit:
	CGO_ENABLED=1 go test -v $(TEST_BUILDFLAGS) -race ./pkg/... ./cmd/...

.PHONY: test-pact
# pact-go v2 is a cgo module that links against libpact_ffi; override the
# CGO_ENABLED=0 exported by Makefile.build.mk so the pact tests can build.
test-pact:
	@echo "Running Pact tests..."
	@if ! command -v pact-mock-service &> /dev/null; then \
		echo "The 'pact-mock-service' command is not found on your PATH. Please install the CLI from the releases page in https://github.com/pact-foundation/pact-ruby-standalone."; \
	else \
		CGO_ENABLED=1 go test -count=1 -v ./pact/... -tags "$(BUILDTAGS)"; \
	fi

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
