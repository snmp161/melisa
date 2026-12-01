GOLANGCI_LINT_VERSION := v2.15.0
GOVULNCHECK_VERSION := v1.10.0

.PHONY: all build clean generate fmt-check tidy-check test fuzz test-integration test-validation vet lint vuln check scripts-check links coverage crap deadcode mutation

all: build

build:
	go build -o melisa ./cmd/melisa

# Regenerate committed amd64/arm64 bindings and embedded objects with pinned inputs.
generate:
	bash scripts/ebpf/generate.sh

fmt-check:
	@unformatted="$$(gofmt -l cmd internal)"; \
	if [ -n "$$unformatted" ]; then \
		echo "Go files need formatting:"; \
		echo "$$unformatted"; \
		exit 1; \
	fi

tidy-check:
	go mod tidy -diff

test:
	go test -race -count=1 -timeout 120s ./...

fuzz:
	for target in FuzzHistogramParsers FuzzTabularParsers FuzzStackParsers FuzzPerToolParsers; do \
		go test -run=^$$target$$ -fuzz=$$target -fuzztime=3s ./internal/bcc || exit 1; \
	done
	for target in FuzzPSIParsers FuzzProcfsParsers FuzzScalarParsers FuzzSystemBlockParser; do \
		go test -run=^$$target$$ -fuzz=$$target -fuzztime=3s ./internal/collector || exit 1; \
	done

vet:
	go vet ./...

lint:
	GOLANGCI_LINT_VERSION="$(GOLANGCI_LINT_VERSION)" bash scripts/ci/golangci-lint.sh run --timeout=5m

vuln:
	go run golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION) ./...

check: fmt-check tidy-check test vet lint vuln scripts-check
	@echo "All checks passed."

scripts-check:
	bash scripts/ci/scripts-check.sh

links:
	bash scripts/ci/links.sh

coverage:
	go test -coverprofile=coverage.out ./...
	go tool cover -func=coverage.out > coverage.txt
	@cat coverage.txt

crap:
	go test -coverprofile=coverage.out ./...
	go run ./scripts/crap coverage.out

deadcode:
	go run golang.org/x/tools/cmd/deadcode@v0.53.0 ./cmd/melisa

mutation:
	bash scripts/ci/mutation.sh

test-integration:
	bash tests/integration/docker_test.sh

test-validation:
	bash tests/validation/run_validation.sh

clean:
	rm -f melisa
	rm -rf .cache/bpf .cache/mutation
