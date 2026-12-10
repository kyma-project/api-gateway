MODULE_NAME ?= api-gateway

# The canonical GitHub repository where official releases are published.
# Forks should NOT change this — it always points to the upstream module repo.
RELEASE_REPOSITORY ?= $(shell cat RELEASE_REPOSITORY)

# Operating system architecture
OS_ARCH ?= $(shell uname -m)

# Operating system type
OS_TYPE ?= $(shell uname)

# Version stored in the image
VERSION ?= dev

# Get the currently used golang install path (in GOPATH/bin, unless GOBIN is set)
ifeq (,$(shell go env GOBIN))
GOBIN=$(shell go env GOPATH)/bin
else
GOBIN=$(shell go env GOBIN)
endif

# Setting SHELL to bash allows bash commands to be executed by recipes.
# Options are set to exit when a recipe line exits non-zero or a piped command fails.
SHELL = /usr/bin/env bash -o pipefail
.SHELLFLAGS = -ec

##@ General

# The help target prints out all targets with their descriptions organized
# beneath their categories. The categories are represented by '##@' and the
# target descriptions by '##'. The awk command is responsible for reading the
# entire set of makefiles included in this invocation, looking for lines of the
# file as xyz: ## something, and then pretty-format the target and help. Then,
# if there's a line with ##@ something, that gets pretty-printed as a category.
# More info on the usage of ANSI control characters for terminal formatting:
# https://en.wikipedia.org/wiki/ANSI_escape_code#SGR_parameters
# More info on the awk command:
# http://linuxcommand.org/lc3_adv_awk.php

.PHONY: help
help: ## Display this help.
	@awk 'BEGIN {FS = ":.*##"; printf "\nUsage:\n  make \033[36m<target>\033[0m\n"} /^[a-zA-Z_0-9-]+:.*?##/ { printf "  \033[36m%-15s\033[0m %s\n", $$1, $$2 } /^##@/ { printf "\n\033[1m%s\033[0m\n", substr($$0, 5) } ' $(MAKEFILE_LIST)

##@ Development

# Generate manifests e.g. CRD, RBAC etc.
.PHONY: manifests
manifests: controller-gen ## Generate WebhookConfiguration, ClusterRole and CustomResourceDefinition objects.
	$(CONTROLLER_GEN) rbac:roleName=manager-role crd webhook output:webhook:artifacts:config=config/admission-webhook paths="./..." output:crd:artifacts:config=config/crd/bases

.PHONY: sync-vendors-crds
sync-vendors-crds: ## Vendor third-party CRDs into hack/crds from Go module dependencies (istio.io/api, gardener/*). Run after bumping these modules in go.mod.
	@set -e; \
	GARDENER_CERT_DIR=$$(go list -m -f '{{.Dir}}' github.com/gardener/cert-management/pkg/apis)/cert/crds; \
	GARDENER_DNS_DIR=$$(go list -m -f '{{.Dir}}' github.com/gardener/external-dns-management)/pkg/apis/dns/crds; \
	ISTIO_CRDS=$$(go list -m -f '{{.Dir}}' istio.io/api)/kubernetes/customresourcedefinitions.gen.yaml; \
	cp $$GARDENER_CERT_DIR/cert.gardener.cloud_certificates.yaml hack/crds/gardener/cert.gardener.cloud_certificate.yaml; \
	cp $$GARDENER_DNS_DIR/dns.gardener.cloud_dnsentries.yaml     hack/crds/gardener/dns.gardener.cloud_dnsentry.yaml; \
	cp $$ISTIO_CRDS                                              hack/crds/istio.gen.yaml; \
	chmod u+w hack/crds/*.yaml hack/crds/gardener/*.yaml; \
	echo "Vendored gardener and istio CRDs from go.mod versions."
	@echo "NOTE: oathkeeper CRD (hack/crds/oathkeeper.ory.sh_rules.yaml) is not in any Go module — still manual."

.PHONY: generate-upgrade-test-manifest
generate-upgrade-test-manifest: manifests kustomize module-version
	$(if $(IMG),,$(error IMG must be set))
	cd config/manager && $(KUSTOMIZE) edit set image controller=${IMG}
	$(KUSTOMIZE) build config/default -o tests/integration/testsuites/upgrade/manifests/upgrade-test-generated-operator-manifest.yaml

# Generate code
.PHONY: generate
generate: controller-gen ## Generate code containing DeepCopy, DeepCopyInto, and DeepCopyObject method implementations.
	$(CONTROLLER_GEN) object:headerFile="hack/boilerplate.go.txt" paths="./..."

.PHONY: fmt
fmt: ## Run go fmt against code.
	go fmt ./...

.PHONY: vet
vet: ## Run go vet against code.
	go vet ./...

.PHONY: test
test: manifests generate fmt vet setup-envtest ## Generate manifests and run tests.
	KUBEBUILDER_CONTROLPLANE_START_TIMEOUT=2m KUBEBUILDER_CONTROLPLANE_STOP_TIMEOUT=2m KUBEBUILDER_ASSETS="$(shell $(ENVTEST) use $(ENVTEST_K8S_VERSION) -p path)" go test $$(go list ./... | grep -v /tests/integration | grep -v /tests/e2e ) -coverprofile cover.out

.PHONY: test-integration-ory
test-integration-ory: generate
	go test -timeout 1h ./tests/integration -v -race -run TestOryJwt

.PHONY: test-migration-zero-downtime-%
test-migration-zero-downtime-%: generate
	go test -timeout 1h ./tests/integration -v -race -run TestOryZeroDowntimeMigration/.*_$*_handler.*

.PHONY: test-upgrade
test-upgrade: generate generate-upgrade-test-manifest
	go test -timeout 1h ./tests/integration -v -race -run TestUpgrade .

# KNOWN GAP: the istio manifests below are pulled from the mutable
# /releases/latest/ redirect and applied without SHA256 verification. A static
# checksum is not possible against a "latest" URL. This is an accepted gap
# because the source (github.com/kyma-project/istio) is a repository we control.
# To close it, pin a specific istio release version and verify the downloaded
# manifests against pinned checksums before applying.
.PHONY: install-istio
install-istio:
	kubectl apply -f https://github.com/kyma-project/istio/releases/latest/download/istio-manager.yaml
	kubectl apply -f https://github.com/kyma-project/istio/releases/latest/download/istio-default-cr.yaml
	kubectl wait -n kyma-system istios/default --for=jsonpath='{.status.state}'=Ready --timeout=300s

.PHONY: install-istio-experimental
install-istio-experimental:
	# KNOWN GAP: unverified /releases/latest/ manifests; accepted because the
	# source (github.com/kyma-project/istio) is a repository we control. See install-istio.
	kubectl apply -f https://github.com/kyma-project/istio/releases/latest/download/istio-manager-experimental.yaml
	kubectl apply -f https://github.com/kyma-project/istio/releases/latest/download/istio-default-cr.yaml
	kubectl wait -n kyma-system istios/default --for=jsonpath='{.status.state}'=Ready --timeout=300s

.PHONY: create-provisioning-info
create-provisioning-info:
	$(if $(DUAL_STACK_ENABLED),,$(error DUAL_STACK_ENABLED must be set))
	printf 'networkDetails:\n  dualStackIPEnabled: %s\n' "$(DUAL_STACK_ENABLED)" \
	  | kubectl create configmap -n kyma-system kyma-provisioning-info \
		  --from-file=details=/dev/stdin \
		  --dry-run=client -o yaml \
	  | kubectl apply -f -

.PHONY: install-istio-manager
install-istio-manager:
	# KNOWN GAP: unverified /releases/latest/ manifest; accepted because the
	# source (github.com/kyma-project/istio) is a repository we control. See install-istio.
	kubectl apply -f https://github.com/kyma-project/istio/releases/latest/download/istio-manager.yaml

##@ Build

.PHONY: build
build: generate fmt vet ## Build manager binary.
	go build -o bin/manager cmd/main.go

.PHONY: run
run: manifests generate fmt vet
	go run ./cmd/main.go

TARGET_OS ?= linux
TARGET_ARCH ?= amd64
.PHONY: docker-build
docker-build:
	$(if $(IMG),,$(error IMG must be set))
	IMG=$(IMG) docker buildx build -t ${IMG} --platform=${TARGET_OS}/${TARGET_ARCH} --build-arg VERSION=${VERSION} .

.PHONY: docker-push
docker-push: ## Push docker image with the manager.
	$(if $(IMG),,$(error IMG must be set))
	docker push ${IMG}

##@ Deployment

ifndef ignore-not-found
  ignore-not-found = false
endif

.PHONY: create-namespace
create-namespace:
	kubectl create namespace kyma-system --dry-run=client -o yaml | kubectl apply -f -
	kubectl label namespace kyma-system istio-injection=enabled --overwrite

.PHONY: deploy
deploy: manifests kustomize module-version ## Deploy controller to the K8s cluster specified in ~/.kube/config.
	$(if $(IMG),,$(error IMG must be set))
	cd config/manager && $(KUSTOMIZE) edit set image controller=${IMG}
	$(KUSTOMIZE) build config/default | kubectl apply -f -

.PHONY: deploy-release
deploy-release: ## Deploy controller from a GitHub release. Requires RELEASE_VERSION.
	$(if $(RELEASE_VERSION),,$(error RELEASE_VERSION is required))
	kubectl apply -f https://github.com/$(RELEASE_REPOSITORY)/releases/download/$(RELEASE_VERSION)/api-gateway-manager.yaml

.PHONY: undeploy
undeploy: kustomize ## Undeploy controller from the K8s cluster specified in ~/.kube/config. Call with ignore-not-found=true to ignore resource not found errors during deletion.
	$(KUSTOMIZE) build config/default | kubectl delete --ignore-not-found=$(ignore-not-found) -f -

.PHONY: e2e-test
e2e-test:
	make -C tests/e2e/tests e2e-test

.PHONY: e2e-test-part1
e2e-test-part1:
	make -C tests/e2e/tests e2e-test-part1

.PHONY: e2e-test-part2
e2e-test-part2:
	make -C tests/e2e/tests e2e-test-part2

.PHONY: e2e-test-parallel
e2e-test-parallel:
	make -C tests/e2e/tests e2e-test-parallel

.PHONY: e2e-test-parallel-a
e2e-test-parallel-a:
	make -C tests/e2e/tests e2e-test-parallel-a

.PHONY: e2e-test-parallel-b
e2e-test-parallel-b:
	make -C tests/e2e/tests e2e-test-parallel-b

.PHONY: e2e-test-gateway
e2e-test-gateway:
	make -C tests/e2e/tests e2e-test-gateway

.PHONY: e2e-test-gateway-oathkeeper
e2e-test-gateway-oathkeeper:
	make -C tests/e2e/tests e2e-test-gateway-oathkeeper

.PHONY: e2e-test-gateway-lifecycle
e2e-test-gateway-lifecycle:
	make -C tests/e2e/tests e2e-test-gateway-lifecycle

.PHONY: e2e-test-custom-domain
e2e-test-custom-domain:
	make -C tests/e2e/tests e2e-test-custom-domain

.PHONY: e2e-test-gateway-gardener
e2e-test-gateway-gardener:
	make -C tests/e2e/tests e2e-test-gateway-gardener

##@ Dependencies

## Location to install dependencies to
LOCALBIN ?= $(shell pwd)/bin
$(LOCALBIN):
	mkdir -p $(LOCALBIN)

## Tool Binaries
KUSTOMIZE ?= $(LOCALBIN)/kustomize
CONTROLLER_GEN ?= $(LOCALBIN)/controller-gen
ENVTEST ?= $(LOCALBIN)/setup-envtest
GOTESTSUM ?= $(LOCALBIN)/gotestsum

## Tool Versions
KUSTOMIZE_VERSION ?= v5.7.1
CONTROLLER_TOOLS_VERSION ?= v0.19.0
ENVTEST_VERSION ?= v0.25.3
GOTESTSUM_VERSION ?= v1.13.0
#ENVTEST_K8S_VERSION is the version of Kubernetes to use for setting up ENVTEST binaries (i.e. 1.31)
ENVTEST_K8S_VERSION ?= $(shell go list -m -f "{{ .Version }}" k8s.io/api | awk -F'[v.]' '{printf "1.%d", $$3}')

.PHONY: kustomize
kustomize: $(KUSTOMIZE) ## Download kustomize locally if necessary.
$(KUSTOMIZE): $(LOCALBIN)
	$(call go-install-tool,$(KUSTOMIZE),sigs.k8s.io/kustomize/kustomize/v5,$(KUSTOMIZE_VERSION))

.PHONY: module-version
module-version:
	sed 's/VERSION/$(VERSION)/g' config/default/kustomization.template.yaml > config/default/kustomization.yaml

.PHONY: controller-gen
controller-gen: $(CONTROLLER_GEN) ## Download controller-gen locally if necessary.
$(CONTROLLER_GEN): $(LOCALBIN)
	$(call go-install-tool,$(CONTROLLER_GEN),sigs.k8s.io/controller-tools/cmd/controller-gen,$(CONTROLLER_TOOLS_VERSION))

.PHONY: gotestsum
gotestsum:
	$(call go-install-tool,$(GOTESTSUM),gotest.tools/gotestsum,$(GOTESTSUM_VERSION))

.PHONY: setup-envtest
setup-envtest: envtest ## Download the binaries required for ENVTEST in the local bin directory.
	@echo "Setting up envtest binaries for Kubernetes version $(ENVTEST_K8S_VERSION)..."
	@$(ENVTEST) use $(ENVTEST_K8S_VERSION) -p path || { \
		echo "Error: Failed to set up envtest binaries for version $(ENVTEST_K8S_VERSION)."; \
		exit 1; \
	}

.PHONY: envtest
envtest: $(ENVTEST) ## Download setup-envtest locally if necessary.
$(ENVTEST): $(LOCALBIN)
	$(call go-install-tool,$(ENVTEST),sigs.k8s.io/controller-runtime/tools/setup-envtest,$(ENVTEST_VERSION))

# go-install-tool will 'go install' any package with custom target and name of binary, if it doesn't exist
# $1 - target path with name of binary
# $2 - package url which can be installed
# $3 - specific version of package
define go-install-tool
@[ -f "$(1)-$(3)" ] && [ "$$(readlink -- "$(1)" 2>/dev/null)" = "$(1)-$(3)" ] || { \
set -e; \
package=$(2)@$(3) ;\
echo "Downloading $${package}" ;\
rm -f $(1) ;\
GOBIN=$(LOCALBIN) go install $${package} ;\
mv $(1) $(1)-$(3) ;\
} ;\
ln -sf $$(realpath $(1)-$(3)) $(1)
endef

.PHONY: module-image
module-image: docker-build docker-push ## Build the Module Image and push it to the registry
	echo "built and pushed module image $(IMG)"

.PHONY: generate-manifests
generate-manifests: kustomize module-version
	$(if $(IMG),,$(error IMG must be set))
	cd config/manager && $(KUSTOMIZE) edit set image controller=${IMG}
	$(KUSTOMIZE) build config/default > api-gateway-manager.yaml

########## Performance Tests ###########
.PHONY: perf-test
perf-test:
	cd performance_tests && ./test.sh

########## Docs generation ###########
CRD_REF_DOCS_VERSION ?= 0.3.0
# SHA256 checksums of the crd-ref-docs release archives, keyed by ${OS_TYPE}_${OS_ARCH} (uname / uname -m).
# From https://github.com/elastic/crd-ref-docs/releases/download/v$(CRD_REF_DOCS_VERSION)/checksums.txt
# Update these when bumping CRD_REF_DOCS_VERSION.
CRD_REF_DOCS_SHA256_Linux_x86_64  = 1ea5cfc51cacd52bff3a3b50d65b33ce4bf61352f0e9766237f689acd6d195aa
CRD_REF_DOCS_SHA256_Linux_arm64   = b5944fdb924925c905ae71863cf1c8b1a855e55346c7faed5aa5c022c382f9a2
CRD_REF_DOCS_SHA256_Darwin_x86_64 = 60a61b9b75147d8b4625b6c52bc7f67556b953f390a95c1bfd594fa711058ae9
CRD_REF_DOCS_SHA256_Darwin_arm64  = 96da8c26d9b503819a5ebbcd24a17bd7ca80364a75107f69c81cab46f1f16392

bin/crd-ref-docs:
	$(eval CRD_REF_DOCS_SHA256 := $(CRD_REF_DOCS_SHA256_$(OS_TYPE)_$(OS_ARCH)))
	$(if $(CRD_REF_DOCS_SHA256),,$(error No crd-ref-docs SHA256 checksum pinned for $(OS_TYPE)_$(OS_ARCH)))
	wget "https://github.com/elastic/crd-ref-docs/releases/download/v$(CRD_REF_DOCS_VERSION)/crd-ref-docs_$(CRD_REF_DOCS_VERSION)_$(OS_TYPE)_$(OS_ARCH).tar.gz" -O bin/crd-ref-docs.tar.gz
	echo "$(CRD_REF_DOCS_SHA256)  bin/crd-ref-docs.tar.gz" | shasum -a 256 --check --quiet
	mkdir -p bin/crd-ref-docs-x
	tar -xzf bin/crd-ref-docs.tar.gz -C bin/crd-ref-docs-x
	rm bin/crd-ref-docs.tar.gz
	mv bin/crd-ref-docs-x/crd-ref-docs bin/crd-ref-docs
	rm -r bin/crd-ref-docs-x

CRD_REF_DOCS_FLAGS = --max-depth=15 --renderer=markdown --config=crd-ref-docs/config.yaml --templates-dir=crd-ref-docs/templates

.PHONY: generate-crd-docs
generate-crd-docs: bin/crd-ref-docs ## Generate CRD docs
	./bin/crd-ref-docs $(CRD_REF_DOCS_FLAGS) --output-path=docs/user/custom-resources/apirule/04-10-apirule-custom-resource.md --source-path=apis/gateway/v2
	sed -i.bak -e 's/Optional: \\{\\}/Optional/g' docs/user/custom-resources/apirule/04-10-apirule-custom-resource.md
	sed -i.bak -e 's/Required: \\{\\}/Required/g' docs/user/custom-resources/apirule/04-10-apirule-custom-resource.md
	sed -i.bak -e 's/XIntOrString: \\{\\}/XIntOrString/g' docs/user/custom-resources/apirule/04-10-apirule-custom-resource.md
	sed -i.bak -e 's/\\}/\}/g' docs/user/custom-resources/apirule/04-10-apirule-custom-resource.md
	sed -i.bak -e 's/\\{/\{/g' docs/user/custom-resources/apirule/04-10-apirule-custom-resource.md
	rm docs/user/custom-resources/apirule/04-10-apirule-custom-resource.md.bak
	./bin/crd-ref-docs $(CRD_REF_DOCS_FLAGS) --output-path=docs/user/custom-resources/apigateway/04-00-apigateway-custom-resource.md --source-path=apis/operator/v1alpha1
	sed -i.bak -e 's/Optional: \\{\\}/Optional/g' docs/user/custom-resources/apigateway/04-00-apigateway-custom-resource.md
	sed -i.bak -e 's/Required: \\{\\}/Required/g' docs/user/custom-resources/apigateway/04-00-apigateway-custom-resource.md
	sed -i.bak -e 's/XIntOrString: \\{\\}/XIntOrString/g' docs/user/custom-resources/apigateway/04-00-apigateway-custom-resource.md
	sed -i.bak -e 's/\\}/\}/g' docs/user/custom-resources/apigateway/04-00-apigateway-custom-resource.md
	sed -i.bak -e 's/\\{/\{/g' docs/user/custom-resources/apigateway/04-00-apigateway-custom-resource.md
	rm docs/user/custom-resources/apigateway/04-00-apigateway-custom-resource.md.bak
	./bin/crd-ref-docs $(CRD_REF_DOCS_FLAGS) --output-path=docs/user/custom-resources/ratelimit/04-10-ratelimit-custom-resource.md --source-path=apis/gateway/ratelimit/v1alpha1
	sed -i.bak -e 's/Optional: \\{\\}/Optional/g' docs/user/custom-resources/ratelimit/04-10-ratelimit-custom-resource.md 
	sed -i.bak -e 's/Required: \\{\\}/Required/g' docs/user/custom-resources/ratelimit/04-10-ratelimit-custom-resource.md 
	sed -i.bak -e 's/XIntOrString: \\{\\}/XIntOrString/g' docs/user/custom-resources/ratelimit/04-10-ratelimit-custom-resource.md
	sed -i.bak -e 's/\\}/\}/g' docs/user/custom-resources/ratelimit/04-10-ratelimit-custom-resource.md
	sed -i.bak -e 's/\\{/\{/g' docs/user/custom-resources/ratelimit/04-10-ratelimit-custom-resource.md
	rm docs/user/custom-resources/ratelimit/04-10-ratelimit-custom-resource.md.bak
	./bin/crd-ref-docs $(CRD_REF_DOCS_FLAGS) --output-path=docs/user/custom-resources/externalgateway/externalgateway-custom-resource.md --source-path=apis/gateway/external/v1alpha1
	sed -i.bak -e 's/Optional: \\{\\}/Optional/g' docs/user/custom-resources/externalgateway/externalgateway-custom-resource.md
	sed -i.bak -e 's/Required: \\{\\}/Required/g' docs/user/custom-resources/externalgateway/externalgateway-custom-resource.md
	sed -i.bak -e 's/XIntOrString: \\{\\}/XIntOrString/g' docs/user/custom-resources/externalgateway/externalgateway-custom-resource.md
	sed -i.bak -e 's/\\}/\}/g' docs/user/custom-resources/externalgateway/externalgateway-custom-resource.md
	sed -i.bak -e 's/\\{/\{/g' docs/user/custom-resources/externalgateway/externalgateway-custom-resource.md
	rm docs/user/custom-resources/externalgateway/externalgateway-custom-resource.md.bak