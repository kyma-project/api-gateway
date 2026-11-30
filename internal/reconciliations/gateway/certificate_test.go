package gateway

import (
	"context"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"time"

	"github.com/gardener/cert-management/pkg/apis/cert/v1alpha1"
	"github.com/kyma-project/api-gateway/internal/version"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	v1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

var _ = Describe("Certificate", func() {
	Context("reconcileCertificate", func() {
		It("should create Certificate with secret name and domain", func() {
			// given
			k8sClient := createFakeClient()

			// when
			err := reconcileCertificate(context.Background(), k8sClient, "test", "test-domain.com", "test-cert-secret")

			// then
			Expect(err).ShouldNot(HaveOccurred())

			cert := v1alpha1.Certificate{}
			Expect(k8sClient.Get(context.Background(), client.ObjectKey{Name: "test", Namespace: certificateDefaultNamespace}, &cert)).Should(Succeed())
			Expect(*cert.Spec.SecretName).To(Equal("test-cert-secret"))
			Expect(*cert.Spec.CommonName).To(Equal("*.test-domain.com"))
		})

		It("should configure kyma-gateway-certs and expected secret labels for Gardener path", func() {
			// given
			apiGateway := getApiGateway(true)
			k8sClient := createFakeClient()

			// when
			err := reconcileKymaGatewayCertificate(context.Background(), k8sClient, apiGateway, "some.gardener.domain")

			// then
			Expect(err).ShouldNot(HaveOccurred())

			cert := v1alpha1.Certificate{}
			Expect(k8sClient.Get(context.Background(), client.ObjectKey{Name: kymaGatewayCertificateName, Namespace: certificateDefaultNamespace}, &cert)).Should(Succeed())
			Expect(*cert.Spec.SecretName).To(Equal(kymaGatewayCertSecretName))
			Expect(*cert.Spec.CommonName).To(Equal("*.some.gardener.domain"))
			Expect(cert.Spec.SecretLabels).To(Equal(map[string]string{
				"kyma-project.io/module":      "api-gateway",
				"app.kubernetes.io/name":      "api-gateway-operator",
				"app.kubernetes.io/instance":  "api-gateway-operator-default",
				"app.kubernetes.io/version":   version.GetModuleVersion(),
				"app.kubernetes.io/component": "operator",
				"app.kubernetes.io/part-of":   "api-gateway",
			}))
		})

	})

	Context("reconcileNonGardenerCertificateSecret", func() {
		It("should create Certificate with default name and namespace", func() {
			// given
			apiGateway := getApiGateway(true)
			k8sClient := createFakeClient()

			// when
			err := reconcileNonGardenerCertificateSecret(context.Background(), k8sClient, apiGateway)

			// then
			Expect(err).ShouldNot(HaveOccurred())

			secret := v1.Secret{}
			Expect(k8sClient.Get(context.Background(), client.ObjectKey{Name: kymaGatewayCertSecretName, Namespace: certificateDefaultNamespace}, &secret)).Should(Succeed())
			Expect(secret.Data).To(HaveKey("tls.key"))
			Expect(secret.Data).To(HaveKey("tls.crt"))
			Expect(secret.Labels).To(Equal(map[string]string{
				"kyma-project.io/module":      "api-gateway",
				"app.kubernetes.io/name":      "api-gateway-operator",
				"app.kubernetes.io/instance":  "api-gateway-operator-default",
				"app.kubernetes.io/version":   version.GetModuleVersion(),
				"app.kubernetes.io/component": "operator",
				"app.kubernetes.io/part-of":   "api-gateway",
			}))
		})

		It("should not contain certificate that will expire in one month", func() {
			// given
			apiGateway := getApiGateway(true)
			k8sClient := createFakeClient()

			// when
			err := reconcileNonGardenerCertificateSecret(context.Background(), k8sClient, apiGateway)

			// then
			Expect(err).ShouldNot(HaveOccurred())

			secret := v1.Secret{}
			Expect(k8sClient.Get(context.Background(), client.ObjectKey{Name: kymaGatewayCertSecretName, Namespace: certificateDefaultNamespace}, &secret)).Should(Succeed())
			Expect(secret.Data).To(HaveKey("tls.crt"))
			willExpireInOneMonth, err := certificateExpireInOneMonth(string(secret.Data["tls.crt"]))
			Expect(err).ShouldNot(HaveOccurred())
			Expect(willExpireInOneMonth).To(BeFalse())
		})

		It("should keep the same certificate across reconciles", func() {
			// given
			apiGateway := getApiGateway(true)
			k8sClient := createFakeClient()

			Expect(reconcileNonGardenerCertificateSecret(context.Background(), k8sClient, apiGateway)).Should(Succeed())
			first := v1.Secret{}
			Expect(k8sClient.Get(context.Background(), client.ObjectKey{Name: kymaGatewayCertSecretName, Namespace: certificateDefaultNamespace}, &first)).Should(Succeed())

			// when
			Expect(reconcileNonGardenerCertificateSecret(context.Background(), k8sClient, apiGateway)).Should(Succeed())

			// then
			second := v1.Secret{}
			Expect(k8sClient.Get(context.Background(), client.ObjectKey{Name: kymaGatewayCertSecretName, Namespace: certificateDefaultNamespace}, &second)).Should(Succeed())
			Expect(second.Data["tls.crt"]).To(Equal(first.Data["tls.crt"]))
			Expect(second.Data["tls.key"]).To(Equal(first.Data["tls.key"]))
		})

		It("should regenerate when the existing certificate is invalid", func() {
			// given
			apiGateway := getApiGateway(true)
			k8sClient := createFakeClient()

			stale := &v1.Secret{
				ObjectMeta: metav1.ObjectMeta{Name: kymaGatewayCertSecretName, Namespace: certificateDefaultNamespace},
				Type:       v1.SecretTypeOpaque,
				Data: map[string][]byte{
					"tls.crt": []byte("not a certificate"),
					"tls.key": []byte("not a key"),
				},
			}
			Expect(k8sClient.Create(context.Background(), stale)).Should(Succeed())

			// when
			Expect(reconcileNonGardenerCertificateSecret(context.Background(), k8sClient, apiGateway)).Should(Succeed())

			// then
			secret := v1.Secret{}
			Expect(k8sClient.Get(context.Background(), client.ObjectKey{Name: kymaGatewayCertSecretName, Namespace: certificateDefaultNamespace}, &secret)).Should(Succeed())
			_, err := certificateExpireInOneMonth(string(secret.Data["tls.crt"]))
			Expect(err).ShouldNot(HaveOccurred())
		})

		It("should delete the secret when the gateway is disabled", func() {
			// given
			apiGateway := getApiGateway(true)
			k8sClient := createFakeClient()
			Expect(reconcileNonGardenerCertificateSecret(context.Background(), k8sClient, apiGateway)).Should(Succeed())

			// when
			disabled := getApiGateway(false)
			Expect(reconcileNonGardenerCertificateSecret(context.Background(), k8sClient, disabled)).Should(Succeed())

			// then
			secret := v1.Secret{}
			err := k8sClient.Get(context.Background(), client.ObjectKey{Name: kymaGatewayCertSecretName, Namespace: certificateDefaultNamespace}, &secret)
			Expect(err).Should(HaveOccurred())
		})
	})
})

func certificateExpireInOneMonth(certPEM string) (bool, error) {
	block, _ := pem.Decode([]byte(certPEM))
	if block == nil {
		return false, errors.New("failed to parse certificate PEM")
	}

	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return false, err
	}

	plusOneMonth := time.Now().AddDate(0, 1, 0)
	return plusOneMonth.After(cert.NotAfter), nil
}
