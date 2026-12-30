package modules

import (
	"bytes"
	"context"
	_ "embed"
	"testing"
	"time"

	v2 "github.com/kyma-project/api-gateway/apis/gateway/v2"
	"github.com/kyma-project/api-gateway/apis/operator/v1alpha1"
	"github.com/kyma-project/api-gateway/tests/e2e/pkg/helpers/client"
	"github.com/kyma-project/api-gateway/tests/e2e/pkg/setup"
	k8serrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/e2e-framework/klient/decoder"
	"sigs.k8s.io/e2e-framework/klient/k8s"
	"sigs.k8s.io/e2e-framework/klient/k8s/resources"
	"sigs.k8s.io/e2e-framework/klient/wait"
	"sigs.k8s.io/e2e-framework/klient/wait/conditions"
)

//go:embed operator_v1alpha1_apigateway.yaml
var apiGatewayTemplate []byte

type ApiGatewayCROptions struct {
	Template []byte
}

func WithAPIGatewayTemplate(template string) ApiGatewayCROption {
	return func(opts *ApiGatewayCROptions) {
		opts.Template = []byte(template)
	}
}

type ApiGatewayCROption func(*ApiGatewayCROptions)

func CreateApiGatewayCR(t *testing.T, options ...ApiGatewayCROption) error {
	t.Helper()
	t.Log("Creating APIGateway custom resource")
	opts := &ApiGatewayCROptions{
		Template: apiGatewayTemplate,
	}
	for _, opt := range options {
		opt(opts)
	}

	r, err := client.ResourcesClient(t)
	if err != nil {
		t.Logf("Failed to get resources client: %v", err)
		return err
	}

	err = v1alpha1.AddToScheme(r.GetScheme())
	if err != nil {
		t.Logf("Failed to add APIGateway v1alpha1 scheme: %v", err)
		return err
	}

	icr := &v1alpha1.APIGateway{}
	err = decoder.Decode(
		bytes.NewBuffer(opts.Template),
		icr,
	)
	if err != nil {
		t.Logf("Failed to decode APIGateway custom resource template: %v", err)
		return err
	}

	// Adopt an existing CR rather than recreating it to avoid churning the
	// wildcard DNSEntry and poisoning the systemd-resolved negative cache.
	existing := &v1alpha1.APIGateway{}
	getErr := r.Get(t.Context(), icr.GetName(), icr.GetNamespace(), existing)
	switch {
	case getErr == nil:
		t.Logf("APIGateway custom resource %s/%s already exists, adopting it", icr.GetNamespace(), icr.GetName())
		if err := waitForAPIGatewayCRReadiness(t, r, existing); err != nil {
			t.Logf("Failed to wait for existing APIGateway custom resource readiness: %v", err)
			return err
		}
		return nil
	case !k8serrors.IsNotFound(getErr):
		t.Logf("Failed to check for existing APIGateway custom resource: %v", getErr)
		return getErr
	}

	err = r.Create(t.Context(), icr)
	if err != nil {
		t.Logf("Failed to create APIGateway custom resource: %v", err)
		return err
	}

	setup.DeclareCleanup(t, func() {
		t.Log("Cleaning up APIGateway after the tests")
		err := TeardownApiGatewayCR(t, options...)
		if err != nil {
			t.Logf("Failed to clean up APIGateway custom resource: %v", err)
		} else {
			t.Log("APIGateway custom resource cleaned up successfully")
		}
	})

	err = waitForAPIGatewayCRReadiness(t, r, icr)
	if err != nil {
		t.Logf("Failed to wait for APIGateway custom resource readiness: %v", err)
		return err
	}

	t.Log("APIGateway custom resource created successfully")
	return nil
}

func waitForAPIGatewayCRReadiness(t *testing.T, r *resources.Resources, apiGateway *v1alpha1.APIGateway) error {
	t.Helper()
	t.Log("Waiting for APIGateway custom resource to be ready")

	clock := time.Now()

	err := wait.For(conditions.New(r).ResourceMatch(apiGateway, func(obj k8s.Object) bool {
		apiGateway := obj.(*v1alpha1.APIGateway)

		t.Logf("Waiting for APIGateway custom resource %s to be ready", obj.GetName())
		t.Logf("Elapsed time: %s", time.Since(clock))

		return apiGateway.Status.State == v1alpha1.Ready
	}), wait.WithTimeout(apiGwTimeout))

	if err != nil {
		t.Logf("Failed to wait for APIGateway custom resource to be ready: %v", err)
		return err
	}

	t.Log("APIGateway custom resource is ready")
	return nil
}

const apiGwTimeout = time.Minute * 2

func waitForAPIGatewayCRDeletion(t *testing.T, r *resources.Resources, icr *v1alpha1.APIGateway) error {
	t.Helper()
	t.Log("Waiting for APIGateway custom resource to be deleted")

	err := wait.For(conditions.New(r).ResourceDeleted(icr), wait.WithTimeout(apiGwTimeout))
	if err != nil {
		t.Logf("Failed to wait for APIGateway custom resource deletion: %v", err)
		return err
	}

	t.Log("APIGateway custom resource deleted successfully")
	return nil
}

func TeardownApiGatewayCR(t *testing.T, options ...ApiGatewayCROption) error {
	t.Helper()
	t.Log("Beginning cleanup of APIGateway custom resource")
	opts := &ApiGatewayCROptions{
		Template: apiGatewayTemplate,
	}
	for _, opt := range options {
		opt(opts)
	}

	r, err := client.ResourcesClient(t)
	if err != nil {
		t.Logf("Failed to get resources client: %v", err)
		return err
	}

	err = v1alpha1.AddToScheme(r.GetScheme())
	if err != nil {
		t.Logf("Failed to add APIGateway v1alpha1 scheme: %v", err)
		return err
	}

	if err := waitForAPIRulesGone(t, r); err != nil {
		t.Logf("APIRules did not clear before APIGateway teardown: %v", err)
	}

	icr := &v1alpha1.APIGateway{}
	t.Log("Deleting APIGateway custom resource")
	err = decoder.Decode(
		bytes.NewBuffer(opts.Template),
		icr,
	)
	if err != nil {
		t.Logf("Failed to decode APIGateway custom resource template: %v", err)
		return err
	}

	err = r.Delete(setup.GetCleanupContext(), icr)
	if err != nil {
		t.Logf("Failed to delete APIGateway custom resource: %v", err)
		if k8serrors.IsNotFound(err) {
			t.Log("APIGateway custom resource not found, nothing to delete")
			return nil
		}
		return err
	}

	return waitForAPIGatewayCRDeletion(t, r, icr)
}

const apiRulesGoneTimeout = 20 * time.Minute

// waitForAPIRulesGone polls every minute (up to 20 minutes) until no APIRules
// exist cluster-wide. Test namespaces are terminating at this point, so this
// just waits for Kubernetes GC to finish before the APIGateway CR is deleted.
func waitForAPIRulesGone(t *testing.T, r *resources.Resources) error {
	t.Helper()
	if err := v2.AddToScheme(r.GetScheme()); err != nil {
		return err
	}
	return wait.For(func(ctx context.Context) (bool, error) {
		list := &v2.APIRuleList{}
		if err := r.List(ctx, list); err != nil {
			return false, err
		}
		if len(list.Items) > 0 {
			t.Logf("Waiting for %d APIRule(s) to be deleted before tearing down APIGateway CR", len(list.Items))
			return false, nil
		}
		return true, nil
	}, wait.WithTimeout(apiRulesGoneTimeout), wait.WithInterval(time.Minute))
}

func DeleteAPIGateway(t *testing.T, r *resources.Resources, namespace, name string) error {
	t.Helper()
	cr := &v1alpha1.APIGateway{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace}}
	return r.Delete(t.Context(), cr)
}

func AssertAPIGatewayExists(t *testing.T, r *resources.Resources, namespace, name string) error {
	t.Helper()
	t.Logf("Waiting for APIGateway CR %s/%s to exist", namespace, name)
	cr := &v1alpha1.APIGateway{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace}}
	return wait.For(
		conditions.New(r).ResourceMatch(cr, func(obj k8s.Object) bool {
			_, ok := obj.(*v1alpha1.APIGateway)
			return ok
		}),
		wait.WithTimeout(apiGwTimeout),
	)
}
