package kyma_gateway_lifecycle

import (
	"context"
	"fmt"
	"testing"
	"time"

	_ "embed"

	operatorv1alpha1 "github.com/kyma-project/api-gateway/apis/operator/v1alpha1"
	apigatewayasserts "github.com/kyma-project/api-gateway/tests/e2e/pkg/asserts/gateway"
	"github.com/kyma-project/api-gateway/tests/e2e/pkg/asserts/resourceasserts"
	e2eclient "github.com/kyma-project/api-gateway/tests/e2e/pkg/helpers/client"
	httpbinhelpers "github.com/kyma-project/api-gateway/tests/e2e/pkg/helpers/httpbin"
	infrahelpers "github.com/kyma-project/api-gateway/tests/e2e/pkg/helpers/infrastructure"
	modulehelpers "github.com/kyma-project/api-gateway/tests/e2e/pkg/helpers/modules"
	"github.com/stretchr/testify/require"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/e2e-framework/pkg/envconf"
)

const (
	checkTimeout          = 2 * time.Minute
	apiGatewayCRNamespace = "kyma-system"
	apiGatewayCRName      = "default"
)

//go:embed vs.yaml
var VirtualService string

func TestKymaGatewayLifecycle(t *testing.T) {
	t.Run("Kyma Gateway is not removed when there is a VirtualService", func(t *testing.T) {
		require.NoError(t, modulehelpers.CreateApiGatewayCR(t))
		svcName, _, err := httpbinhelpers.DeployHttpbin(t, apiGatewayCRNamespace)
		require.NoError(t, err, "Failed to deploy httpbin service")

		vsName := "kyma-vs-" + envconf.RandomName("", 6)
		vs, err := infrahelpers.CreateResourceWithTemplateValues(
			t,
			VirtualService,
			map[string]any{
				"Name":            vsName,
				"Namespace":       apiGatewayCRNamespace,
				"Host":            "local.kyma.dev",
				"Gateway":         apiGatewayCRNamespace + "/kyma-gateway",
				"DestinationHost": fmt.Sprintf("%s.%s.svc.cluster.local", svcName, apiGatewayCRNamespace),
			},
		)
		require.NoError(t, err, "Failed to create VirtualService resource")

		r, err := e2eclient.ResourcesClient(t)
		require.NoError(t, err)

		cr := operatorv1alpha1.APIGateway{ObjectMeta: metav1.ObjectMeta{Name: apiGatewayCRName, Namespace: apiGatewayCRNamespace}}
		require.NoError(t, r.Get(context.Background(), cr.GetName(), cr.GetNamespace(), &cr), "Failed to get APIGateway CR")
		cr.Spec.EnableKymaGateway = new(false)
		require.NoError(t, r.Update(context.Background(), &cr), "Failed to update APIGateway CR to disable Kyma Gateway")

		apigatewayasserts.AssertAPIGatewayCRWarning(t, r, apiGatewayCRNamespace, apiGatewayCRName)
		apigatewayasserts.AssertAPIGatewayCRDescriptionContains(t, r, apiGatewayCRNamespace, apiGatewayCRName, "There are custom resources that block the deletion of Kyma Gateway")

		require.NoError(t, r.Delete(context.Background(), vs), "Failed to delete VirtualService resource")

		resourceasserts.AssertResourceDoesNotExist(t, r, resourceasserts.Resource("networking.istio.io", "v1beta1", "VirtualService", vs.GetName(), vs.GetNamespace()), checkTimeout)
		apigatewayasserts.AssertAPIGatewayCRReady(t, r, apiGatewayCRNamespace, apiGatewayCRName)
		apigatewayasserts.AssertAPIGatewayCRDescriptionContains(t, r, apiGatewayCRNamespace, apiGatewayCRName, "Successfully reconciled")
	})

	t.Run("Kyma Gateway is removed when there is no blocking resources", func(t *testing.T) {
		require.NoError(t, modulehelpers.CreateApiGatewayCR(t))
		r, err := e2eclient.ResourcesClient(t)
		require.NoError(t, err)

		require.NoError(t, modulehelpers.DeleteAPIGateway(t, r, apiGatewayCRNamespace, apiGatewayCRName))
		apigatewayasserts.AssertAPIGatewayCRDeleted(t, r, apiGatewayCRNamespace, apiGatewayCRName)

		resourceasserts.AssertResourceDoesNotExist(t, r, resourceasserts.Resource("networking.istio.io", "v1beta1", "Gateway", "kyma-gateway", apiGatewayCRNamespace), checkTimeout)
	})

	t.Run("Second APIGateway CR is applied to the cluster", func(t *testing.T) {
		require.NoError(t, modulehelpers.CreateApiGatewayCR(t))
		r, err := e2eclient.ResourcesClient(t)
		require.NoError(t, err)

		secondCR := &operatorv1alpha1.APIGateway{
			ObjectMeta: metav1.ObjectMeta{Name: "second-api-gateway-cr", Namespace: apiGatewayCRNamespace},
		}
		require.NoError(t, r.Create(t.Context(), secondCR), "Failed to create second APIGateway CR")

		apigatewayasserts.AssertAPIGatewayCRWarning(t, r, secondCR.Namespace, secondCR.Name)
		apigatewayasserts.AssertAPIGatewayCRDescriptionContains(t, r, secondCR.Namespace, secondCR.Name, "stopped APIGateway CR reconciliation: only APIGateway CR default reconciles the module")
		apigatewayasserts.AssertAPIGatewayCRReady(t, r, apiGatewayCRNamespace, apiGatewayCRName)
		apigatewayasserts.AssertAPIGatewayCRDescriptionContains(t, r, apiGatewayCRNamespace, apiGatewayCRName, "Successfully reconciled")

		require.NoError(t, modulehelpers.DeleteAPIGateway(t, r, apiGatewayCRNamespace, secondCR.Name), "Failed to delete second APIGateway CR")
	})
}
