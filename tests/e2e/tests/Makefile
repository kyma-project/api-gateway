.PHONY: gotestsum
gotestsum:
	@test -s $(LOCALBIN)/gotestsum || GOBIN=$(LOCALBIN) go install gotest.tools/gotestsum@latest

.PHONY: e2e-test
e2e-test: gotestsum
	@echo "Running e2e tests"
	go clean -testcache
	gotestsum --packages github.com/kyma-project/api-gateway/tests/e2e/tests/asterisk --format testname --rerun-fails --junitfile asterisk-tests.xml --jsonfile asterisk-tests.json
	gotestsum --packages github.com/kyma-project/api-gateway/tests/e2e/tests/cors --format testname --rerun-fails --junitfile cors-tests.xml --jsonfile cors-tests.json
	gotestsum --packages github.com/kyma-project/api-gateway/tests/e2e/tests/expose_methods_on_paths --format testname --rerun-fails --junitfile expose_methods_on_paths-tests.xml --jsonfile expose_methods_on_paths-tests.json -- -timeout 20m
	gotestsum --packages github.com/kyma-project/api-gateway/tests/e2e/tests/extauth --format testname --rerun-fails --junitfile extauth-tests.xml --jsonfile extauth-tests.json -- -timeout 20m
	gotestsum --packages github.com/kyma-project/api-gateway/tests/e2e/tests/jwt --format testname --rerun-fails --junitfile jwt-tests.xml --jsonfile jwt-tests.json
	gotestsum --packages github.com/kyma-project/api-gateway/tests/e2e/tests/no_auth --format testname --rerun-fails --junitfile no_auth-tests.xml --jsonfile no_auth-tests.json
	gotestsum --packages github.com/kyma-project/api-gateway/tests/e2e/tests/request --format testname --rerun-fails --junitfile request-tests.xml --jsonfile request-tests.json
	gotestsum --packages github.com/kyma-project/api-gateway/tests/e2e/tests/service --format testname --rerun-fails --junitfile service-tests.xml --jsonfile service-tests.json -- -timeout 20m
	gotestsum --packages github.com/kyma-project/api-gateway/tests/e2e/tests/short_host --format testname --rerun-fails --junitfile short_host-tests.xml --jsonfile short_host-tests.json
	gotestsum --packages github.com/kyma-project/api-gateway/tests/e2e/tests/rate_limit/local_rate_limit --format testname --rerun-fails --junitfile rate_limit-local-tests.xml --jsonfile rate_limit-local-tests.json
	gotestsum --packages github.com/kyma-project/api-gateway/tests/e2e/tests/rate_limit/local_rate_limit_ingress --format testname --rerun-fails --junitfile rate_limit-ingress-tests.xml --jsonfile rate_limit-ingress-tests.json
	gotestsum --packages github.com/kyma-project/api-gateway/tests/e2e/tests/validation --format testname --rerun-fails --junitfile validation-tests.xml --jsonfile validation-tests.json
	gotestsum --packages github.com/kyma-project/api-gateway/tests/e2e/tests/extgateway --format testname --rerun-fails --junitfile extgateway-tests.xml --jsonfile extgateway-tests.json -- -timeout 20m
	gotestsum --packages github.com/kyma-project/api-gateway/tests/e2e/tests/gateway/kyma_gateway --format testname --rerun-fails --junitfile kyma_gateway-tests.xml --jsonfile kyma_gateway-tests.json
	gotestsum --packages github.com/kyma-project/api-gateway/tests/e2e/tests/gateway/kyma_gateway_k3d --format testname --rerun-fails --junitfile kyma_gateway_k3d-tests.xml --jsonfile kyma_gateway_k3d-tests.json
	gotestsum --packages github.com/kyma-project/api-gateway/tests/e2e/tests/gateway/deletion --format testname --rerun-fails --junitfile deletion-tests.xml --jsonfile deletion-tests.json

	@echo "E2E tests completed successfully"

.PHONY: e2e-test-part1
e2e-test-part1: gotestsum
	@echo "Running e2e tests part 1"
	go clean -testcache
	gotestsum --packages github.com/kyma-project/api-gateway/tests/e2e/tests/asterisk --format testname --rerun-fails --junitfile asterisk-tests.xml --jsonfile asterisk-tests.json
	gotestsum --packages github.com/kyma-project/api-gateway/tests/e2e/tests/cors --format testname --rerun-fails --junitfile cors-tests.xml --jsonfile cors-tests.json
	gotestsum --packages github.com/kyma-project/api-gateway/tests/e2e/tests/expose_methods_on_paths --format testname --rerun-fails --junitfile expose_methods_on_paths-tests.xml --jsonfile expose_methods_on_paths-tests.json -- -timeout 20m
	gotestsum --packages github.com/kyma-project/api-gateway/tests/e2e/tests/request --format testname --rerun-fails --junitfile request-tests.xml --jsonfile request-tests.json
	gotestsum --packages github.com/kyma-project/api-gateway/tests/e2e/tests/validation --format testname --rerun-fails --junitfile validation-tests.xml --jsonfile validation-tests.json
	gotestsum --packages github.com/kyma-project/api-gateway/tests/e2e/tests/extgateway --format testname --rerun-fails --junitfile extgateway-tests.xml --jsonfile extgateway-tests.json -- -timeout 20m
	gotestsum --packages github.com/kyma-project/api-gateway/tests/e2e/tests/gateway/kyma_gateway --format testname --rerun-fails --junitfile kyma_gateway-tests.xml --jsonfile kyma_gateway-tests.json -- -timeout 20m
	gotestsum --packages github.com/kyma-project/api-gateway/tests/e2e/tests/gateway/kyma_gateway_k3d --format testname --rerun-fails --junitfile kyma_gateway_k3d-tests.xml --jsonfile kyma_gateway_k3d-tests.json

	@echo "E2E tests part 1 completed successfully"

.PHONY: e2e-test-part2
e2e-test-part2: gotestsum
	@echo "Running e2e tests part 2"
	go clean -testcache
	gotestsum --packages github.com/kyma-project/api-gateway/tests/e2e/tests/extauth --format testname --rerun-fails --junitfile extauth-tests.xml --jsonfile extauth-tests.json -- -timeout 20m
	gotestsum --packages github.com/kyma-project/api-gateway/tests/e2e/tests/jwt --format testname --rerun-fails --junitfile jwt-tests.xml --jsonfile jwt-tests.json -- -timeout 20m
	gotestsum --packages github.com/kyma-project/api-gateway/tests/e2e/tests/no_auth --format testname --rerun-fails --junitfile no_auth-tests.xml --jsonfile no_auth-tests.json
	gotestsum --packages github.com/kyma-project/api-gateway/tests/e2e/tests/service --format testname --rerun-fails --junitfile service-tests.xml --jsonfile service-tests.json -- -timeout 20m
	gotestsum --packages github.com/kyma-project/api-gateway/tests/e2e/tests/rate_limit/local_rate_limit --format testname --rerun-fails --junitfile rate_limit-local-tests.xml --jsonfile rate_limit-local-tests.json
	gotestsum --packages github.com/kyma-project/api-gateway/tests/e2e/tests/rate_limit/local_rate_limit_ingress --format testname --rerun-fails --junitfile rate_limit-ingress-tests.xml --jsonfile rate_limit-ingress-tests.json
	gotestsum --packages github.com/kyma-project/api-gateway/tests/e2e/tests/short_host --format testname --rerun-fails --junitfile short_host-tests.xml --jsonfile short_host-tests.json
	gotestsum --packages github.com/kyma-project/api-gateway/tests/e2e/tests/gateway/deletion --format testname --rerun-fails --junitfile deletion-tests.xml --jsonfile deletion-tests.json

	@echo "E2E tests part 2 completed successfully"

# Namespace-isolated suites, split across two clusters (parallel-a and parallel-b) so each
# cluster handles fewer packages and finishes faster.
#
# parallel-a: the three heaviest suites (extauth, jwt, service); no rate_limit_ingress needed.
# parallel-b: remaining nine suites; rate_limit_ingress runs last on its own because it writes
#             RateLimit in istio-system, which affects the shared ingress gateway.
#
# APIGateway/default is created up front in each target so every suite sees AlreadyExists,
# registers no cleanup, and none of them deletes the CR while others still depend on it.
.PHONY: e2e-test-parallel-a
e2e-test-parallel-a: gotestsum
	@echo "Running parallel e2e tests (group a: extauth jwt service)"
	go clean -testcache
	kubectl apply -f ../pkg/helpers/modules/operator_v1alpha1_apigateway.yaml
	kubectl wait apigateways/default --for=jsonpath='{.status.state}'=Ready --timeout=300s
	gotestsum --format testname --rerun-fails --junitfile parallel-a-tests.xml --jsonfile parallel-a-tests.json \
		--packages "github.com/kyma-project/api-gateway/tests/e2e/tests/extauth \
		            github.com/kyma-project/api-gateway/tests/e2e/tests/jwt \
		            github.com/kyma-project/api-gateway/tests/e2e/tests/service" \
		-- -p 3 -parallel 20 -timeout 25m
	@echo "Parallel e2e tests (group a) completed successfully"

.PHONY: e2e-test-parallel-b
e2e-test-parallel-b: gotestsum
	@echo "Running parallel e2e tests (group b: remaining suites)"
	go clean -testcache
	kubectl apply -f ../pkg/helpers/modules/operator_v1alpha1_apigateway.yaml
	kubectl wait apigateways/default --for=jsonpath='{.status.state}'=Ready --timeout=300s
	gotestsum --format testname --rerun-fails --junitfile parallel-b-tests.xml --jsonfile parallel-b-tests.json \
		--packages "github.com/kyma-project/api-gateway/tests/e2e/tests/asterisk \
		            github.com/kyma-project/api-gateway/tests/e2e/tests/cors \
		            github.com/kyma-project/api-gateway/tests/e2e/tests/expose_methods_on_paths \
		            github.com/kyma-project/api-gateway/tests/e2e/tests/request \
		            github.com/kyma-project/api-gateway/tests/e2e/tests/validation \
		            github.com/kyma-project/api-gateway/tests/e2e/tests/extgateway \
		            github.com/kyma-project/api-gateway/tests/e2e/tests/no_auth \
		            github.com/kyma-project/api-gateway/tests/e2e/tests/short_host \
		            github.com/kyma-project/api-gateway/tests/e2e/tests/rate_limit/local_rate_limit" \
		-- -p 9 -parallel 20 -timeout 25m
	gotestsum --packages github.com/kyma-project/api-gateway/tests/e2e/tests/rate_limit/local_rate_limit_ingress \
		--format testname --rerun-fails --junitfile rate_limit-ingress-tests.xml --jsonfile rate_limit-ingress-tests.json
	@echo "Parallel e2e tests (group b) completed successfully"

# Convenience target: runs both groups sequentially (for local full runs).
.PHONY: e2e-test-parallel
e2e-test-parallel: e2e-test-parallel-a e2e-test-parallel-b

# Gateway lifecycle suites: each creates, deletes or mutates APIGateway/default, so they run
# serially within each job. Split across two clusters so the Oathkeeper-heavy kyma_gateway
# suite runs in parallel with the lighter kyma_gateway_lifecycle + kyma_gateway_k3d + deletion.
.PHONY: e2e-test-gateway-oathkeeper
e2e-test-gateway-oathkeeper: gotestsum
	@echo "Running gateway oathkeeper e2e tests"
	go clean -testcache
	gotestsum --packages github.com/kyma-project/api-gateway/tests/e2e/tests/gateway/kyma_gateway \
		--format testname --rerun-fails --junitfile kyma_gateway-tests.xml --jsonfile kyma_gateway-tests.json -- -timeout 20m
	@echo "Gateway oathkeeper e2e tests completed successfully"

.PHONY: e2e-test-gateway-lifecycle
e2e-test-gateway-lifecycle: gotestsum
	@echo "Running gateway lifecycle e2e tests"
	go clean -testcache
	gotestsum --packages github.com/kyma-project/api-gateway/tests/e2e/tests/gateway/kyma_gateway_lifecycle \
		--format testname --rerun-fails --junitfile kyma_gateway_lifecycle-tests.xml --jsonfile kyma_gateway_lifecycle-tests.json -- -timeout 20m
	gotestsum --packages github.com/kyma-project/api-gateway/tests/e2e/tests/gateway/kyma_gateway_k3d \
		--format testname --rerun-fails --junitfile kyma_gateway_k3d-tests.xml --jsonfile kyma_gateway_k3d-tests.json
	gotestsum --packages github.com/kyma-project/api-gateway/tests/e2e/tests/gateway/deletion \
		--format testname --rerun-fails --junitfile deletion-tests.xml --jsonfile deletion-tests.json
	@echo "Gateway lifecycle e2e tests completed successfully"

# Convenience target: runs both gateway groups sequentially (for local full runs).
.PHONY: e2e-test-gateway
e2e-test-gateway: e2e-test-gateway-oathkeeper e2e-test-gateway-lifecycle

.PHONY: e2e-test-custom-domain
e2e-test-custom-domain: gotestsum
	@echo "Running e2e tests for custom domain"
	go clean -testcache
	gotestsum --packages github.com/kyma-project/api-gateway/tests/e2e/tests/custom_domain --format testname --rerun-fails --junitfile custom_domain-tests.xml --jsonfile custom_domain-tests.json -- -timeout 20m
	@echo "E2E tests for custom domain completed successfully"

.PHONY: e2e-test-gateway-gardener
e2e-test-gateway-gardener: gotestsum
	@echo "Running e2e tests for gateway gardener"
	go clean -testcache
	gotestsum --packages github.com/kyma-project/api-gateway/tests/e2e/tests/gateway/kyma_gateway_gardener --format testname --rerun-fails --junitfile gardener-tests.xml --jsonfile gardener-tests.json
	@echo "E2E tests for gateway gardener completed successfully"
