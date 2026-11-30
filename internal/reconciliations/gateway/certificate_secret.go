package gateway

import (
	"context"
	"fmt"
	"time"

	"github.com/kyma-project/api-gateway/apis/operator/v1alpha1"
	"github.com/kyma-project/api-gateway/internal/controller/certificate"
	"github.com/kyma-project/api-gateway/internal/version"
	v1 "k8s.io/api/core/v1"
	k8serrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/util/cert"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

const (
	tlsCrtDataKey = "tls.crt"
	tlsKeyDataKey = "tls.key"

	// nonGardenerCertMaxAge is the validity of the self-signed fallback certificate generated for
	// non-Gardener (e.g. k3d) clusters. It is long-lived on purpose: the certificate is generated
	// once and kept, and there is no issuer to rotate it.
	nonGardenerCertMaxAge = 10 * 365 * 24 * time.Hour

	// nonGardenerCertRenewBefore is how long before expiry an existing fallback certificate is
	// considered stale and gets regenerated.
	nonGardenerCertRenewBefore = 30 * 24 * time.Hour
)

func reconcileNonGardenerCertificateSecret(ctx context.Context, k8sClient client.Client, apiGatewayCR v1alpha1.APIGateway) error {
	isEnabled := isKymaGatewayEnabled(apiGatewayCR)
	ctrl.Log.Info("Reconciling Certificate Secret", "KymaGatewayEnabled", isEnabled, "name", kymaGatewayCertSecretName, "namespace", certificateDefaultNamespace)

	if !isEnabled || apiGatewayCR.IsInDeletion() {
		return deleteSecret(ctx, k8sClient, kymaGatewayCertSecretName, certificateDefaultNamespace)
	}

	// The fallback certificate is self-signed and generated once, then kept: regenerating it on every
	// reconcile would churn the TLS secret and trigger needless Istio gateway reloads.
	var existing v1.Secret
	err := k8sClient.Get(ctx, client.ObjectKey{Name: kymaGatewayCertSecretName, Namespace: certificateDefaultNamespace}, &existing)
	switch {
	case err == nil:
		if nonGardenerCertificateValid(existing.Data) {
			return nil
		}
		ctrl.Log.Info("Existing certificate secret is missing or expiring, regenerating", "name", kymaGatewayCertSecretName, "namespace", certificateDefaultNamespace)
	case k8serrors.IsNotFound(err):
		// generate below
	default:
		return fmt.Errorf("failed to get certificate secret %s/%s: %w", certificateDefaultNamespace, kymaGatewayCertSecretName, err)
	}

	certPEM, keyPEM, err := certificate.GenerateSelfSignedCertificate(
		nonGardenerDomainName,
		nil,
		[]string{nonGardenerDomainName, "*." + nonGardenerDomainName},
		nonGardenerCertMaxAge,
	)
	if err != nil {
		return fmt.Errorf("failed to generate self-signed certificate for domain %s: %w", nonGardenerDomainName, err)
	}

	secret := &v1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name:      kymaGatewayCertSecretName,
			Namespace: certificateDefaultNamespace,
			Labels: map[string]string{
				"app.kubernetes.io/name":      "api-gateway-operator",
				"app.kubernetes.io/instance":  "api-gateway-operator-default",
				"app.kubernetes.io/version":   version.GetModuleVersion(),
				"app.kubernetes.io/component": "operator",
				"app.kubernetes.io/part-of":   "api-gateway",
				"kyma-project.io/module":      "api-gateway",
			},
		},
		Type: v1.SecretTypeOpaque,
		Data: map[string][]byte{
			tlsCrtDataKey: certPEM,
			tlsKeyDataKey: keyPEM,
		},
	}

	if err := k8sClient.Create(ctx, secret); err != nil {
		if k8serrors.IsAlreadyExists(err) {
			return k8sClient.Update(ctx, secret)
		}
		return fmt.Errorf("failed to create certificate secret %s/%s: %w", certificateDefaultNamespace, kymaGatewayCertSecretName, err)
	}

	return nil
}

// nonGardenerCertificateValid reports whether the secret already holds a certificate and key that are
// usable and not expiring within nonGardenerCertRenewBefore.
func nonGardenerCertificateValid(data map[string][]byte) bool {
	certPEM, ok := data[tlsCrtDataKey]
	if !ok {
		return false
	}
	if _, ok := data[tlsKeyDataKey]; !ok {
		return false
	}

	certs, err := cert.ParseCertsPEM(certPEM)
	if err != nil || len(certs) == 0 {
		return false
	}

	return time.Now().Add(nonGardenerCertRenewBefore).Before(certs[0].NotAfter)
}

func deleteSecret(ctx context.Context, k8sClient client.Client, name, namespace string) error {
	ctrl.Log.Info("Deleting certificate secret if it exists", "name", name, "namespace", namespace)
	s := v1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name:      name,
			Namespace: namespace,
		},
	}
	err := k8sClient.Delete(ctx, &s)

	if err != nil && !k8serrors.IsNotFound(err) {
		return fmt.Errorf("failed to delete certificate secret %s/%s: %v", certificateDefaultNamespace, name, err)
	}

	ctrl.Log.Info("Successfully deleted certificate secret", "name", name, "namespace", namespace)

	return nil
}
