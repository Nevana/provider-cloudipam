# provider-cloudipam. `make help` lists the targets.

PROJECT        := provider-cloudipam
REGISTRY       ?= ghcr.io/nevana
IMAGE          ?= $(REGISTRY)/$(PROJECT)-controller
PACKAGE        ?= $(REGISTRY)/$(PROJECT)
VERSION        ?= $(shell git describe --tags --dirty --always 2>/dev/null || echo dev)
PLATFORMS      ?= linux/amd64 linux/arm64

# Every go command uses go.mod's Go version, downloaded on first use.
export GOTOOLCHAIN ?= go$(shell awk '$$1 == "go" { print $$2; exit }' go.mod)

WORK               := $(CURDIR)/.work
BIN                := $(WORK)/bin
ENVTEST_K8S        ?= 1.34.x
# The version crossplane/provider-template pins; it keeps spec.capabilities when it builds the package.
CROSSPLANE_VERSION ?= v2.3.4
GOLANGCI_VERSION   ?= v2.15.0
CYCLONEDX_VERSION  ?= v1.12.0
CROSSPLANE         := $(BIN)/crossplane
ENVTEST_ASSETS      = $(shell go run sigs.k8s.io/controller-runtime/tools/setup-envtest@release-0.23 use $(ENVTEST_K8S) --bin-dir $(BIN)/envtest -p path)

.DEFAULT_GOAL := help
.PHONY: help generate build test e2e lint vuln check check-diff image sbom xpkg run install-crds clean

help: ## Show this list
	@grep -E '^[a-z-]+:.*##' $(MAKEFILE_LIST) | awk -F':.*## ' '{printf "%-12s %s\n", $$1, $$2}'

generate: ## Regenerate CRD wrappers, deepcopy, method sets and package/crds
	cd apis && go generate -tags generate ./...

build: ## Build the provider binary into bin/
	CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X github.com/Nevana/$(PROJECT)/internal/version.Version=$(VERSION)" \
		-o bin/provider ./cmd/provider

test: ## Unit tests, plus CRD validation against a real API server (envtest)
	KUBEBUILDER_ASSETS="$(ENVTEST_ASSETS)" go test ./... -count=1 -race -coverprofile=cover.out

e2e: ## The provider against envtest and a real cloudipam; needs CLOUDIPAM_URL and CLOUDIPAM_TOKEN of a disposable server
	KUBEBUILDER_ASSETS="$(ENVTEST_ASSETS)" go test -tags e2e ./test/e2e/ -count=1 -v -timeout 15m

lint: ## golangci-lint
	go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_VERSION) run ./...

vuln: ## Known vulnerabilities in the dependencies
	go run golang.org/x/vuln/cmd/govulncheck@latest ./...

check-diff: generate ## Fail when generated files are out of date
	go mod tidy
	git diff --exit-code -- . ':!cover.out' || { echo "run make generate and go mod tidy, then commit the result"; exit 1; }

check: lint vuln test check-diff ## Everything that needs no cloudipam
	go vet ./... && go vet -tags e2e ./test/...

image: ## Build the runtime image for one platform into the local Docker daemon (PLATFORM=linux/amd64)
	docker buildx build --platform $(or $(PLATFORM),linux/amd64) --build-arg VERSION=$(VERSION) -t $(IMAGE):$(VERSION) --load .

sbom: image ## Write the SBOM (CycloneDX) of the binary in the runtime image into _output/
	@mkdir -p _output
	id=$$(docker create $(IMAGE):$(VERSION)) && docker cp $$id:/usr/local/bin/provider _output/provider && docker rm $$id
	go run github.com/CycloneDX/cyclonedx-gomod/cmd/cyclonedx-gomod@$(CYCLONEDX_VERSION) bin -json -std \
		-version $(VERSION) -output _output/$(PROJECT)-$(VERSION).cdx.json _output/provider

# Built from source, so Go's checksum database stops the build when the module changed.
$(CROSSPLANE):
	GOBIN=$(BIN) GOSUMDB=sum.golang.org go install -trimpath github.com/crossplane/cli/v2/cmd/crossplane@$(CROSSPLANE_VERSION)

xpkg: $(CROSSPLANE) image ## Build the Crossplane package with the runtime image embedded into _output/
	@mkdir -p _output
	$(CROSSPLANE) xpkg build --package-root=package --examples-root=examples \
		--embed-runtime-image=$(IMAGE):$(VERSION) -o _output/$(PROJECT)-$(VERSION).xpkg

install-crds: ## Apply the CRDs to the current kubectl context
	kubectl apply --server-side -f package/crds

run: install-crds ## Run the provider out of cluster against the current kubectl context
	go run ./cmd/provider --debug

clean: ## Remove build output
	rm -rf bin _output cover.out
