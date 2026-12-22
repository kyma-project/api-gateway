package kyma_gateway

import (
	"context"
	"testing"
	"time"

	apigatewayasserts "github.com/kyma-project/api-gateway/tests/e2e/pkg/asserts/gateway"
	"github.com/kyma-project/api-gateway/tests/e2e/pkg/asserts/resourceasserts"
	e2eclient "github.com/kyma-project/api-gateway/tests/e2e/pkg/helpers/client"
	modulehelpers "github.com/kyma-project/api-gateway/tests/e2e/pkg/helpers/modules"
	"github.com/kyma-project/api-gateway/tests/e2e/pkg/helpers/v1access"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/e2e-framework/klient/wait"
	"sigs.k8s.io/e2e-framework/klient/wait/conditions"
)

const (
	checkTimeout          = 2 * time.Minute
	apiGatewayCRNamespace = "kyma-system"
	apiGatewayCRName      = "default"
)

var oathkeeperResources = []resourceasserts.StructCheck{
	resourceasserts.Resource("apps", "v1", "Deployment", "ory-oathkeeper", apiGatewayCRNamespace),
	resourceasserts.Resource("", "v1", "ConfigMap", "ory-oathkeeper-config", apiGatewayCRNamespace),
	resourceasserts.Resource("apiextensions.k8s.io", "v1", "CustomResourceDefinition", "rules.oathkeeper.ory.sh", ""),
	resourceasserts.Resource("", "v1", "Secret", "ory-oathkeeper-jwks-secret", apiGatewayCRNamespace),
	resourceasserts.Resource("", "v1", "Service", "ory-oathkeeper-api", apiGatewayCRNamespace),
	resourceasserts.Resource("", "v1", "Service", "ory-oathkeeper-proxy", apiGatewayCRNamespace),
	resourceasserts.Resource("", "v1", "Service", "ory-oathkeeper-maester-metrics", apiGatewayCRNamespace),
	resourceasserts.Resource("", "v1", "ServiceAccount", "ory-oathkeeper", apiGatewayCRNamespace),
	resourceasserts.Resource("", "v1", "ServiceAccount", "oathkeeper-maester-account", apiGatewayCRNamespace),
	resourceasserts.Resource("rbac.authorization.k8s.io", "v1", "ClusterRole", "oathkeeper-maester-role", ""),
	resourceasserts.Resource("rbac.authorization.k8s.io", "v1", "ClusterRoleBinding", "oathkeeper-maester-role-binding", ""),
	resourceasserts.Resource("security.istio.io", "v1beta1", "PeerAuthentication", "ory-oathkeeper-maester-metrics", apiGatewayCRNamespace),
	resourceasserts.Resource("policy", "v1", "PodDisruptionBudget", "ory-oathkeeper", apiGatewayCRNamespace),
}

func TestKymaGateway(t *testing.T) {
	t.Run("Oathkeeper is installed and uninstalled depending on APIGateway presence", func(t *testing.T) {
		r, err := e2eclient.ResourcesClient(t)
		require.NoError(t, err)
		require.NoError(t, v1access.CreateAllowAPIRuleV1Signatures(context.Background(), r, t))
		require.NoError(t, modulehelpers.CreateApiGatewayCR(t))

		resourceasserts.AssertResourceExists(t, r, resourceasserts.Resource("networking.istio.io", "v1beta1", "Gateway", "kyma-gateway", apiGatewayCRNamespace), checkTimeout)
		require.NoError(t, wait.For(
			conditions.New(r).DeploymentAvailable("ory-oathkeeper", apiGatewayCRNamespace),
			wait.WithTimeout(2*time.Minute),
		), "Deployment %s/%s should be Ready", apiGatewayCRNamespace, "ory-oathkeeper")

		for _, rc := range oathkeeperResources {
			resourceasserts.AssertResourceExists(t, r, rc, checkTimeout)
		}

		require.NoError(t, modulehelpers.DeleteAPIGateway(t, r, apiGatewayCRNamespace, apiGatewayCRName))
		apigatewayasserts.AssertAPIGatewayCRDeleted(t, r, apiGatewayCRNamespace, apiGatewayCRName)

		for _, rc := range oathkeeperResources {
			resourceasserts.AssertResourceDoesNotExist(t, r, rc, checkTimeout)
		}
	})

	t.Run("Oathkeeper is not installed when there is no api-gateway-config ConfigMap", func(t *testing.T) {
		r, err := e2eclient.ResourcesClient(t)
		require.NoError(t, err)
		require.NoError(t, v1access.CreateAllowAPIRuleV1Signatures(context.Background(), r, t))
		require.NoError(t, modulehelpers.CreateApiGatewayCR(t))

		cm := corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: v1access.V1AccessConfigMapName, Namespace: v1access.V1AccessConfigMapNamespace}}
		// CreateAllowAPIRuleV1Signatures registers a t.Cleanup to delete this ConfigMap. The manual delete
		// here tests behavior when the ConfigMap is deleted mid-run
		require.NoError(t, r.Delete(context.Background(), &cm))

		resourceasserts.AssertResourceDoesNotExist(t, r, resourceasserts.Resource("", "v1", "ConfigMap", v1access.V1AccessConfigMapName, v1access.V1AccessConfigMapNamespace), checkTimeout)
		require.NoError(t, modulehelpers.DeleteAPIGateway(t, r, apiGatewayCRNamespace, apiGatewayCRName))
		apigatewayasserts.AssertAPIGatewayCRDeleted(t, r, apiGatewayCRNamespace, apiGatewayCRName)

		require.NoError(t, modulehelpers.CreateApiGatewayCR(t))
		for _, rc := range oathkeeperResources {
			resourceasserts.AssertResourceDoesNotExist(t, r, rc, checkTimeout)
		}
	})
}
