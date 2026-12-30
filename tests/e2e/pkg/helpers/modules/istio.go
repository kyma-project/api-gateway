package modules

import (
	"bytes"
	_ "embed"
	"testing"
	"time"

	"github.com/kyma-project/api-gateway/tests/e2e/pkg/helpers/client"
	"github.com/kyma-project/api-gateway/tests/e2e/pkg/setup"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/e2e-framework/klient/decoder"
	"sigs.k8s.io/e2e-framework/klient/k8s"
	"sigs.k8s.io/e2e-framework/klient/k8s/resources"
	"sigs.k8s.io/e2e-framework/klient/wait"
	"sigs.k8s.io/e2e-framework/klient/wait/conditions"
)

//go:embed operator_v1alpha2_istio_ext_authorizers.yaml
var IstioExtAuthorizersTemplate string

// PatchIstioCR reads the current Istio CR, applies the given template as its new state,
// and registers a cleanup that restores the original.
func PatchIstioCR(t *testing.T, template string) error {
	t.Helper()
	t.Log("Patching Istio custom resource")

	r, err := client.ResourcesClient(t)
	if err != nil {
		t.Logf("Failed to get resources client: %v", err)
		return err
	}

	// Read the current CR so we can restore it in cleanup
	originalCR := &unstructured.Unstructured{}
	originalCR.SetGroupVersionKind(istioGVK())
	if err := r.Get(t.Context(), "default", "kyma-system", originalCR); err != nil {
		t.Logf("Failed to read current Istio custom resource: %v", err)
		return err
	}

	desired := &unstructured.Unstructured{}
	if err := decoder.Decode(bytes.NewBufferString(template), desired); err != nil {
		t.Logf("Failed to decode Istio custom resource template: %v", err)
		return err
	}
	desired.SetResourceVersion(originalCR.GetResourceVersion())

	if err := r.Update(t.Context(), desired); err != nil {
		t.Logf("Failed to patch Istio custom resource: %v", err)
		return err
	}

	setup.DeclareCleanup(t, func() {
		t.Log("Restoring Istio custom resource to original state")
		current := &unstructured.Unstructured{}
		current.SetGroupVersionKind(istioGVK())
		if err := r.Get(setup.GetCleanupContext(), "default", "kyma-system", current); err != nil {
			t.Logf("Failed to read Istio custom resource for restore: %v", err)
			return
		}
		originalCR.SetResourceVersion(current.GetResourceVersion())
		if err := r.Update(setup.GetCleanupContext(), originalCR); err != nil {
			t.Logf("Failed to restore Istio custom resource: %v", err)
			return
		}
		t.Log("Istio custom resource restored successfully")

		// Wait for istiod to finish rolling after the restore — otherwise the
		// next package races the rollout and hits `validation.istio.io: no route to host`.
		// Best-effort: log and continue on timeout rather than failing a finished test.
		if err := waitForIstioReady(t, r); err != nil {
			t.Logf("Istio custom resource did not settle to Ready after restore: %v", err)
		}
	})

	return nil
}

const istioReadyTimeout = 5 * time.Minute

// waitForIstioReady waits for the Istio CR to reach Ready and istiod to be
// Available. The CR transitions through Processing during the rollout, so
// the Ready check naturally covers the entire roll.
func waitForIstioReady(t *testing.T, r *resources.Resources) error {
	t.Helper()
	istio := &unstructured.Unstructured{}
	istio.SetGroupVersionKind(istioGVK())
	istio.SetName("default")
	istio.SetNamespace("kyma-system")

	if err := wait.For(conditions.New(r).ResourceMatch(istio, func(obj k8s.Object) bool {
		u, ok := obj.(*unstructured.Unstructured)
		if !ok {
			return false
		}
		state, found, err := unstructured.NestedString(u.Object, "status", "state")
		if err != nil || !found {
			return false
		}
		return state == "Ready"
	}), wait.WithTimeout(istioReadyTimeout)); err != nil {
		return err
	}

	return wait.For(conditions.New(r).DeploymentAvailable("istiod", "istio-system"),
		wait.WithTimeout(istioReadyTimeout))
}

func istioGVK() schema.GroupVersionKind {
	return schema.GroupVersionKind{
		Group:   "operator.kyma-project.io",
		Version: "v1alpha2",
		Kind:    "Istio",
	}
}
