package modules

import (
	"bytes"
	_ "embed"
	"github.com/kyma-project/api-gateway/tests/e2e/pkg/helpers/tlog"
	"testing"
	"time"

	"github.com/kyma-project/api-gateway/tests/e2e/pkg/helpers/client"
	k8serrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/e2e-framework/klient/k8s/resources"

	"github.com/kyma-project/api-gateway/apis/operator/v1alpha1"
	"github.com/kyma-project/api-gateway/tests/e2e/pkg/setup"
	"sigs.k8s.io/e2e-framework/klient/decoder"
	"sigs.k8s.io/e2e-framework/klient/k8s"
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
	tlog.Log(t, "Creating APIGateway custom resource")
	opts := &ApiGatewayCROptions{
		Template: apiGatewayTemplate,
	}
	for _, opt := range options {
		opt(opts)
	}

	r, err := client.ResourcesClient(t)
	if err != nil {
		tlog.Logf(t, "Failed to get resources client: %v", err)
		return err
	}

	err = v1alpha1.AddToScheme(r.GetScheme())
	if err != nil {
		tlog.Logf(t, "Failed to add APIGateway v1alpha1 scheme: %v", err)
		return err
	}

	icr := &v1alpha1.APIGateway{}
	err = decoder.Decode(
		bytes.NewBuffer(opts.Template),
		icr,
	)
	if err != nil {
		tlog.Logf(t, "Failed to decode APIGateway custom resource template: %v", err)
		return err
	}

	created, err := createOrReuseAPIGatewayCR(t, r, icr)
	if err != nil {
		tlog.Logf(t, "Failed to create APIGateway custom resource: %v", err)
		return err
	}
	if !created {
		// CR already present (pre-created for a shared cluster, or created by a concurrent
		// suite). Skip cleanup registration so this suite never deletes a CR it does not own.
		tlog.Log(t, "APIGateway custom resource already exists, skipping create and cleanup registration")
	} else {
		setup.DeclareCleanup(t, func() {
			tlog.Log(t, "Cleaning up APIGateway after the tests")
			err := TeardownApiGatewayCR(t, options...)
			if err != nil {
				tlog.Logf(t, "Failed to clean up APIGateway custom resource: %v", err)
			} else {
				tlog.Log(t, "APIGateway custom resource cleaned up successfully")
			}
		})
	}

	err = waitForAPIGatewayCRReadiness(t, r, icr)
	if err != nil {
		tlog.Logf(t, "Failed to wait for APIGateway custom resource readiness: %v", err)
		return err
	}

	tlog.Log(t, "APIGateway custom resource created successfully")
	return nil
}

// createOrReuseAPIGatewayCR creates the APIGateway CR and reports whether this call created it.
// An existing CR is reused, except when it is being deleted: a terminating CR never becomes
// Ready again, so wait for the deletion to finish and create a fresh one.
func createOrReuseAPIGatewayCR(t *testing.T, r *resources.Resources, icr *v1alpha1.APIGateway) (bool, error) {
	t.Helper()
	err := r.Create(t.Context(), icr)
	if err == nil {
		return true, nil
	}
	if !k8serrors.IsAlreadyExists(err) {
		return false, err
	}

	existing := &v1alpha1.APIGateway{}
	if err := r.Get(t.Context(), icr.GetName(), icr.GetNamespace(), existing); err != nil {
		if k8serrors.IsNotFound(err) {
			// Deleted between Create and Get; retry the create.
			return createOrReuseAPIGatewayCR(t, r, icr)
		}
		return false, err
	}
	if existing.GetDeletionTimestamp() == nil {
		return false, nil
	}

	tlog.Log(t, "Existing APIGateway custom resource is being deleted, waiting before recreating it")
	if err := waitForAPIGatewayCRDeletion(t, r, existing); err != nil {
		return false, err
	}
	// The API server rejects Create when resourceVersion is set.
	icr.SetResourceVersion("")
	return createOrReuseAPIGatewayCR(t, r, icr)
}

func waitForAPIGatewayCRReadiness(t *testing.T, r *resources.Resources, apiGateway *v1alpha1.APIGateway) error {
	t.Helper()
	tlog.Log(t, "Waiting for APIGateway custom resource to be ready")

	clock := time.Now()

	err := wait.For(conditions.New(r).ResourceMatch(apiGateway, func(obj k8s.Object) bool {
		apiGateway := obj.(*v1alpha1.APIGateway)

		tlog.Logf(t, "Waiting for APIGateway custom resource %s to be ready", obj.GetName())
		tlog.Logf(t, "Elapsed time: %s", time.Since(clock))

		return apiGateway.Status.State == v1alpha1.Ready
	}), wait.WithTimeout(apiGwTimeout))

	if err != nil {
		tlog.Logf(t, "Failed to wait for APIGateway custom resource to be ready: %v", err)
		return err
	}

	tlog.Log(t, "APIGateway custom resource is ready")
	return nil
}

const apiGwTimeout = time.Minute * 2

func waitForAPIGatewayCRDeletion(t *testing.T, r *resources.Resources, icr *v1alpha1.APIGateway) error {
	t.Helper()
	tlog.Log(t, "Waiting for APIGateway custom resource to be deleted")

	err := wait.For(conditions.New(r).ResourceDeleted(icr), wait.WithTimeout(apiGwTimeout))
	if err != nil {
		tlog.Logf(t, "Failed to wait for APIGateway custom resource deletion: %v", err)
		return err
	}

	tlog.Log(t, "APIGateway custom resource deleted successfully")
	return nil
}

func TeardownApiGatewayCR(t *testing.T, options ...ApiGatewayCROption) error {
	t.Helper()
	tlog.Log(t, "Beginning cleanup of APIGateway custom resource")
	opts := &ApiGatewayCROptions{
		Template: apiGatewayTemplate,
	}
	for _, opt := range options {
		opt(opts)
	}

	r, err := client.ResourcesClient(t)
	if err != nil {
		tlog.Logf(t, "Failed to get resources client: %v", err)
		return err
	}

	err = v1alpha1.AddToScheme(r.GetScheme())
	if err != nil {
		tlog.Logf(t, "Failed to add APIGateway v1alpha1 scheme: %v", err)
		return err
	}

	icr := &v1alpha1.APIGateway{}
	tlog.Log(t, "Deleting APIGateway custom resource")
	err = decoder.Decode(
		bytes.NewBuffer(opts.Template),
		icr,
	)
	if err != nil {
		tlog.Logf(t, "Failed to decode APIGateway custom resource template: %v", err)
		return err
	}

	err = r.Delete(setup.GetCleanupContext(), icr)
	if err != nil {
		tlog.Logf(t, "Failed to delete APIGateway custom resource: %v", err)
		if k8serrors.IsNotFound(err) {
			tlog.Log(t, "APIGateway custom resource not found, nothing to delete")
			return nil
		}
		return err
	}

	return waitForAPIGatewayCRDeletion(t, r, icr)
}

func DeleteAPIGateway(t *testing.T, r *resources.Resources, namespace, name string) error {
	t.Helper()
	cr := &v1alpha1.APIGateway{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace}}
	return r.Delete(t.Context(), cr)
}

func AssertAPIGatewayExists(t *testing.T, r *resources.Resources, namespace, name string) error {
	t.Helper()
	tlog.Logf(t, "Waiting for APIGateway CR %s/%s to exist", namespace, name)
	cr := &v1alpha1.APIGateway{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace}}
	return wait.For(
		conditions.New(r).ResourceMatch(cr, func(obj k8s.Object) bool {
			_, ok := obj.(*v1alpha1.APIGateway)
			return ok
		}),
		wait.WithTimeout(apiGwTimeout),
	)
}
