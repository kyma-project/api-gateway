package gateway

import (
	"context"

	v1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"

	certv1alpha1 "github.com/gardener/cert-management/pkg/apis/cert/v1alpha1"
	dnsv1alpha1 "github.com/gardener/external-dns-management/pkg/apis/dns/v1alpha1"
	gatewayv1beta1 "github.com/kyma-project/api-gateway/apis/gateway/v1beta1"
	"github.com/kyma-project/api-gateway/apis/operator/v1alpha1"
	"github.com/kyma-project/api-gateway/internal/controller"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/onsi/gomega/types"
	istioapiv1beta1 "istio.io/api/networking/v1beta1"
	"istio.io/client-go/pkg/apis/networking/v1alpha3"
	networkingv1beta1 "istio.io/client-go/pkg/apis/networking/v1beta1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

const (
	testIstioIngressGatewayLoadBalancerIp = "172.0.0.1"
	resourceListPath                      = "../../../manifests/controlled_resources_list.yaml"
)

var _ = Describe("Kyma Gateway reconciliation", func() {
	It("Should add finalizer when EnableKymaGateway is true", func() {
		// given
		apiGateway := getApiGateway(true)

		k8sClient := createFakeClient(&apiGateway)

		// when
		result := ReconcileKymaGateway(context.Background(), k8sClient, &apiGateway, resourceListPath)

		// then
		Expect(result.NestedError()).To(BeNil())
		Expect(result.IsReady()).To(BeTrue())

		Expect(k8sClient.Get(context.Background(), client.ObjectKeyFromObject(&apiGateway), &apiGateway)).Should(Succeed())
		Expect(apiGateway.GetFinalizers()).To(ContainElement(KymaGatewayFinalizer))
	})

	It("Should add condition on successful reconcile ", func() {
		// given
		apiGateway := getApiGateway(true)

		k8sClient := createFakeClient(&apiGateway)

		// when
		result := ReconcileKymaGateway(context.Background(), k8sClient, &apiGateway, resourceListPath)

		// then
		Expect(result.NestedError()).To(BeNil())
		Expect(result.IsReady()).To(BeTrue())
		gatewayCond := meta.FindStatusCondition(result.Conditions(), v1alpha1.ConditionTypeKymaGateway)
		Expect(gatewayCond).ToNot(BeNil())
		Expect(gatewayCond.Type).To(Equal(v1alpha1.ConditionTypeKymaGateway))
		Expect(gatewayCond.Reason).To(Equal(v1alpha1.ReasonKymaGatewayReconcileSucceeded))
		Expect(gatewayCond.Status).To(Equal(metav1.ConditionTrue))
	})

	It("Should name of blocking resource in condition for warning", func() {
		blockingVs := getVirtualService(KymaGatewayFullName)
		result := testShouldDeleteKymaGatewayNonGardenerResources(func(gw v1alpha1.APIGateway) v1alpha1.APIGateway {
			gw.Spec.EnableKymaGateway = ptr.To(false)
			return gw
		}, controller.Warning, BeFalse(), ContainElement(KymaGatewayFinalizer), &blockingVs)

		gatewayCond := meta.FindStatusCondition(result.Conditions(), v1alpha1.ConditionTypeKymaGateway)
		Expect(gatewayCond).ToNot(BeNil())
		Expect(gatewayCond.Type).To(Equal(v1alpha1.ConditionTypeKymaGateway))
		Expect(gatewayCond.Reason).To(Equal(v1alpha1.ReasonKymaGatewayDeletionBlocked))
		Expect(gatewayCond.Status).To(Equal(metav1.ConditionFalse))
		Expect(gatewayCond.Message).To(ContainSubstring(blockingVs.Name))
	})

	Context("Non-Gardener cluster", func() {
		It("Should not create gateway when Spec doesn't contain EnableKymaGateway flag", func() {
			// given
			apiGateway := v1alpha1.APIGateway{
				ObjectMeta: metav1.ObjectMeta{
					Name: "test",
				},
			}

			k8sClient := createFakeClient(&apiGateway)

			// when
			result := ReconcileKymaGateway(context.Background(), k8sClient, &apiGateway, resourceListPath)

			// then
			Expect(result.NestedError()).To(BeNil())
			Expect(result.IsReady()).To(BeTrue())

			created := v1alpha3.Gateway{}
			err := k8sClient.Get(context.Background(), client.ObjectKey{Name: KymaGatewayName, Namespace: KymaGatewayNamespace}, &created)
			Expect(errors.IsNotFound(err)).To(BeTrue())

			Expect(meta.FindStatusCondition(result.Conditions(), v1alpha1.ConditionTypeKymaGateway)).To(BeNil())
		})

		It("Should not create gateway when EnableKymaGateway is false", func() {
			// given
			apiGateway := getApiGateway(false)

			k8sClient := createFakeClient(&apiGateway)

			// when
			result := ReconcileKymaGateway(context.Background(), k8sClient, &apiGateway, resourceListPath)

			// then
			Expect(result.NestedError()).To(BeNil())
			Expect(result.IsReady()).To(BeTrue())

			created := v1alpha3.Gateway{}
			err := k8sClient.Get(context.Background(), client.ObjectKey{Name: KymaGatewayName, Namespace: KymaGatewayNamespace}, &created)
			Expect(errors.IsNotFound(err)).To(BeTrue())

			Expect(meta.FindStatusCondition(result.Conditions(), v1alpha1.ConditionTypeKymaGateway)).To(BeNil())
		})

		It("Should create gateway with *.local.kyma.dev hosts when EnableKymaGateway is true and no Gardener shoot-info exists", func() {
			// given
			apiGateway := getApiGateway(true)

			k8sClient := createFakeClient(&apiGateway)

			// when
			result := ReconcileKymaGateway(context.Background(), k8sClient, &apiGateway, resourceListPath)

			// then
			Expect(result.NestedError()).To(BeNil())
			Expect(result.IsReady()).To(BeTrue())

			created := v1alpha3.Gateway{}
			Expect(k8sClient.Get(context.Background(), client.ObjectKey{Name: KymaGatewayName, Namespace: KymaGatewayNamespace}, &created)).Should(Succeed())

			for _, server := range created.Spec.GetServers() {
				Expect(server.Hosts).To(ContainElement("*.local.kyma.dev"))
			}
		})

		It("Should create secret with default certificate when EnableKymaGateway is true and no Gardener shoot-info exists", func() {
			// given
			apiGateway := getApiGateway(true)

			k8sClient := createFakeClient(&apiGateway)

			// when
			result := ReconcileKymaGateway(context.Background(), k8sClient, &apiGateway, resourceListPath)

			// then
			Expect(result.NestedError()).To(BeNil())
			Expect(result.IsReady()).To(BeTrue())

			secret := corev1.Secret{}
			Expect(k8sClient.Get(context.Background(), client.ObjectKey{Name: kymaGatewayCertSecretName, Namespace: certificateDefaultNamespace}, &secret)).Should(Succeed())
			Expect(secret.Data).To(HaveKey("tls.key"))
			Expect(secret.Data).To(HaveKey("tls.crt"))
		})

		It("Should create secret with default certificate and no Gardener resources "+
			"when Kyma Gateway is enabled and no domain is defined in Gardener shoot-info", func() {
			// given
			apiGateway := getApiGateway(true)

			cm := corev1.ConfigMap{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "shoot-info",
					Namespace: "kube-system",
				},
			}

			k8sClient := createFakeClient(&apiGateway, &cm)

			// when
			result := ReconcileKymaGateway(context.Background(), k8sClient, &apiGateway, resourceListPath)

			// then
			Expect(result.NestedError()).To(BeNil())
			Expect(result.IsReady()).To(BeTrue())

			secret := corev1.Secret{}
			Expect(k8sClient.Get(context.Background(),
				client.ObjectKey{Name: kymaGatewayCertSecretName, Namespace: certificateDefaultNamespace}, &secret)).
				Should(Succeed())

			Expect(secret.Data).To(HaveKey("tls.key"))
			Expect(secret.Data).To(HaveKey("tls.crt"))

			cert := certv1alpha1.Certificate{}
			err := k8sClient.Get(context.Background(),
				client.ObjectKey{Name: kymaGatewayCertificateName, Namespace: certificateDefaultNamespace}, &cert)
			Expect(errors.IsNotFound(err)).To(BeTrue())

			dnsEntry := dnsv1alpha1.DNSEntry{}
			err = k8sClient.Get(context.Background(),
				client.ObjectKey{Name: kymaGatewayDnsEntryName, Namespace: kymaGatewayDnsEntryNamespace}, &dnsEntry)
			Expect(errors.IsNotFound(err)).To(BeTrue())
		})

		It("Should create secret with istio-healthz virtual service when EnableKymaGateway is true and no Gardener shoot-info exists", func() {
			// given
			apiGateway := getApiGateway(true)

			k8sClient := createFakeClient(&apiGateway)

			// when
			result := ReconcileKymaGateway(context.Background(), k8sClient, &apiGateway, resourceListPath)

			// then
			Expect(result.NestedError()).To(BeNil())
			Expect(result.IsReady()).To(BeTrue())

			createdVs := networkingv1beta1.VirtualService{}
			Expect(k8sClient.Get(context.Background(), client.ObjectKey{Name: kymaGatewayVirtualServiceName, Namespace: kymaGatewayVirtualServiceNamespace}, &createdVs)).Should(Succeed())
		})

		It("Should not create Certificate and DNSEntry when EnableKymaGateway is true and no Gardener shoot-info exists", func() {
			// given
			apiGateway := getApiGateway(true)

			k8sClient := createFakeClient(&apiGateway)

			// when
			result := ReconcileKymaGateway(context.Background(), k8sClient, &apiGateway, resourceListPath)

			// then
			Expect(result.NestedError()).To(BeNil())
			Expect(result.IsReady()).To(BeTrue())

			cert := certv1alpha1.Certificate{}
			err := k8sClient.Get(context.Background(), client.ObjectKey{Name: kymaGatewayCertificateName, Namespace: certificateDefaultNamespace}, &cert)
			Expect(errors.IsNotFound(err)).To(BeTrue())

			dnsEntry := dnsv1alpha1.DNSEntry{}
			err = k8sClient.Get(context.Background(), client.ObjectKey{Name: kymaGatewayDnsEntryName, Namespace: kymaGatewayDnsEntryNamespace}, &dnsEntry)
			Expect(errors.IsNotFound(err)).To(BeTrue())
		})

		It("Should delete Kyma gateway, certificate secret, virtual service and remove finalizer when EnableKymaGateway is updated to false and finalizer is set", func() {
			result := testShouldDeleteKymaGatewayNonGardenerResources(func(gw v1alpha1.APIGateway) v1alpha1.APIGateway {
				gw.Spec.EnableKymaGateway = ptr.To(false)
				return gw
			}, controller.Ready, BeTrue(), Not(ContainElement(KymaGatewayFinalizer)))

			Expect(meta.FindStatusCondition(result.Conditions(), v1alpha1.ConditionTypeKymaGateway)).To(BeNil())
		})

		It("Should delete Kyma gateway, certificate secret, virtual service  and remove finalizer when EnableKymaGateway is removed and finalizer is set in updated APIGateway", func() {
			result := testShouldDeleteKymaGatewayNonGardenerResources(func(gw v1alpha1.APIGateway) v1alpha1.APIGateway {
				gw.Spec.EnableKymaGateway = nil
				return gw
			}, controller.Ready, BeTrue(), Not(ContainElement(KymaGatewayFinalizer)))

			Expect(meta.FindStatusCondition(result.Conditions(), v1alpha1.ConditionTypeKymaGateway)).To(BeNil())
		})

		It("Should not delete Kyma Gateway, certificate secret, virtual service and finalizer when EnableKymaGateway is updated to false but there is blocking APIRule", func() {
			apiRule := getApiRule(KymaGatewayFullName)
			result := testShouldDeleteKymaGatewayNonGardenerResources(func(gw v1alpha1.APIGateway) v1alpha1.APIGateway {
				gw.Spec.EnableKymaGateway = ptr.To(false)
				return gw
			}, controller.Warning, BeFalse(), ContainElement(KymaGatewayFinalizer), &apiRule)

			Expect(result.NestedError().Error()).To(Equal("could not delete Kyma Gateway since there are 1 custom resource(s) present that block its deletion"))
			Expect(result.Description()).To(Equal("There are custom resources that block the deletion of Kyma Gateway. Please take a look at kyma-system/api-gateway-controller-manager logs to see more information about the warning"))
			gatewayCond := meta.FindStatusCondition(result.Conditions(), v1alpha1.ConditionTypeKymaGateway)
			Expect(gatewayCond).ToNot(BeNil())
			Expect(gatewayCond.Status).To(Equal(metav1.ConditionFalse))
			Expect(gatewayCond.Reason).To(Equal("KymaGatewayDeletionBlocked"))
			Expect(gatewayCond.Message).To(Equal("Kyma Gateway deletion blocked because of the existing custom resources: api-rule"))
		})

		It("Should not delete Kyma Gateway, certificate secret, virtual service and finalizer when EnableKymaGateway is updated to false but there is blocking VirtualService", func() {
			vs := getVirtualService(KymaGatewayFullName)
			result := testShouldDeleteKymaGatewayNonGardenerResources(func(gw v1alpha1.APIGateway) v1alpha1.APIGateway {
				gw.Spec.EnableKymaGateway = ptr.To(false)
				return gw
			}, controller.Warning, BeFalse(), ContainElement(KymaGatewayFinalizer), &vs)

			Expect(result.NestedError().Error()).To(Equal("could not delete Kyma Gateway since there are 1 custom resource(s) present that block its deletion"))
			Expect(result.Description()).To(Equal("There are custom resources that block the deletion of Kyma Gateway. Please take a look at kyma-system/api-gateway-controller-manager logs to see more information about the warning"))
			gatewayCond2 := meta.FindStatusCondition(result.Conditions(), v1alpha1.ConditionTypeKymaGateway)
			Expect(gatewayCond2).ToNot(BeNil())
			Expect(gatewayCond2.Status).To(Equal(metav1.ConditionFalse))
			Expect(gatewayCond2.Reason).To(Equal("KymaGatewayDeletionBlocked"))
			Expect(gatewayCond2.Message).To(Equal("Kyma Gateway deletion blocked because of the existing custom resources: virtual-service"))
		})
	})

	Context("Gardener cluster", func() {
		It("Should create gateway, Virtual Service, DNSEntry and Certificate with shoot-info domain when EnableKymaGateway is true and Gardener shoot-info exists", func() {
			// given
			apiGateway := getApiGateway(true)
			cm := getTestShootInfo()
			igwService := getTestIstioIngressGatewayIpBasedService()
			cert := getTestCertificate(certv1alpha1.StateReady)
			dnsEntry := getTestDnsEntry(dnsv1alpha1.StateReady)

			k8sClient := createFakeClient(&apiGateway, &cm, &igwService, &cert, &dnsEntry,
				&v1.CustomResourceDefinition{ObjectMeta: metav1.ObjectMeta{Name: "dnsentries.dns.gardener.cloud"}},
				&v1.CustomResourceDefinition{ObjectMeta: metav1.ObjectMeta{Name: "certificates.cert.gardener.cloud"}},
			)

			// when
			result := ReconcileKymaGateway(context.Background(), k8sClient, &apiGateway, resourceListPath)

			// then
			Expect(result.NestedError()).To(BeNil())
			Expect(result.IsReady()).To(BeTrue())

			By("Validating KymaGatewayReady condition")
			gatewayCond := meta.FindStatusCondition(result.Conditions(), v1alpha1.ConditionTypeKymaGateway)
			Expect(gatewayCond).ToNot(BeNil())
			Expect(gatewayCond.Status).To(Equal(metav1.ConditionTrue))
			Expect(gatewayCond.Reason).To(Equal(v1alpha1.ReasonKymaGatewayReconcileSucceeded))

			By("Validating CertificateReady condition")
			certCond := meta.FindStatusCondition(result.Conditions(), v1alpha1.ConditionTypeCertificate)
			Expect(certCond).ToNot(BeNil())
			Expect(certCond.Status).To(Equal(metav1.ConditionTrue))
			Expect(certCond.Reason).To(Equal(v1alpha1.ReasonCertificateReconcileSucceeded))

			By("Validating DNSEntryReady condition")
			dnsCond := meta.FindStatusCondition(result.Conditions(), v1alpha1.ConditionTypeDNSEntry)
			Expect(dnsCond).ToNot(BeNil())
			Expect(dnsCond.Status).To(Equal(metav1.ConditionTrue))
			Expect(dnsCond.Reason).To(Equal(v1alpha1.ReasonDNSEntryReconcileSucceeded))

			By("Validating Kyma Gateway")
			createdGateway := v1alpha3.Gateway{}
			Expect(k8sClient.Get(context.Background(), client.ObjectKey{Name: KymaGatewayName, Namespace: KymaGatewayNamespace}, &createdGateway)).Should(Succeed())

			for _, server := range createdGateway.Spec.GetServers() {
				Expect(server.Hosts).To(ContainElement("*.some.gardener.domain"))
			}

			By("Validating istio-healthz Virtual Service")
			createdVs := networkingv1beta1.VirtualService{}
			Expect(k8sClient.Get(context.Background(), client.ObjectKey{Name: kymaGatewayVirtualServiceName, Namespace: kymaGatewayVirtualServiceNamespace}, &createdVs)).Should(Succeed())

			By("Validating DNSEntry")
			createdDnsEntry := dnsv1alpha1.DNSEntry{}
			Expect(k8sClient.Get(context.Background(), client.ObjectKey{Name: kymaGatewayDnsEntryName, Namespace: kymaGatewayDnsEntryNamespace}, &createdDnsEntry)).Should(Succeed())
			Expect(createdDnsEntry.Spec.DNSName).To(Equal("*.some.gardener.domain"))
			Expect(createdDnsEntry.Spec.Targets).To(ContainElement(testIstioIngressGatewayLoadBalancerIp))

			By("Validating Certificate")
			createdCert := certv1alpha1.Certificate{}
			Expect(k8sClient.Get(context.Background(), client.ObjectKey{Name: kymaGatewayCertificateName, Namespace: certificateDefaultNamespace}, &createdCert)).Should(Succeed())
			Expect(*createdCert.Spec.SecretName).To(Equal(kymaGatewayCertSecretName))
			Expect(*createdCert.Spec.CommonName).To(Equal("*.some.gardener.domain"))
		})

		It("Should report Processing when the Certificate is not yet ready and the CR is not already Ready", func() {
			// given
			apiGateway := getApiGateway(true)
			cm := getTestShootInfo()
			igwService := getTestIstioIngressGatewayIpBasedService()
			cert := getTestCertificate(certv1alpha1.StatePending)
			dnsEntry := getTestDnsEntry(dnsv1alpha1.StateReady)

			k8sClient := createFakeClient(&apiGateway, &cm, &igwService, &cert, &dnsEntry,
				&v1.CustomResourceDefinition{ObjectMeta: metav1.ObjectMeta{Name: "dnsentries.dns.gardener.cloud"}},
				&v1.CustomResourceDefinition{ObjectMeta: metav1.ObjectMeta{Name: "certificates.cert.gardener.cloud"}},
			)

			// when
			result := ReconcileKymaGateway(context.Background(), k8sClient, &apiGateway, resourceListPath)

			// then
			Expect(result.State()).To(Equal(controller.Ready))
			gatewayCond := meta.FindStatusCondition(result.Conditions(), v1alpha1.ConditionTypeKymaGateway)
			Expect(gatewayCond).ToNot(BeNil())
			Expect(gatewayCond.Status).To(Equal(metav1.ConditionTrue))
			Expect(gatewayCond.Reason).To(Equal(v1alpha1.ReasonKymaGatewayReconcileSucceeded))
			certCond := meta.FindStatusCondition(result.Conditions(), v1alpha1.ConditionTypeCertificate)
			Expect(certCond).ToNot(BeNil())
			Expect(certCond.Status).To(Equal(metav1.ConditionFalse))
			Expect(certCond.Reason).To(Equal(v1alpha1.ReasonCertificateReconcilePending))
		})

		It("Should report CertificatePending when the Certificate is pending and the CR is already Ready", func() {
			// given
			apiGateway := getApiGateway(true)
			apiGateway.Status.State = v1alpha1.Ready
			cm := getTestShootInfo()
			igwService := getTestIstioIngressGatewayIpBasedService()
			cert := getTestCertificate(certv1alpha1.StatePending)
			dnsEntry := getTestDnsEntry(dnsv1alpha1.StateReady)

			k8sClient := createFakeClient(&apiGateway, &cm, &igwService, &cert, &dnsEntry,
				&v1.CustomResourceDefinition{ObjectMeta: metav1.ObjectMeta{Name: "dnsentries.dns.gardener.cloud"}},
				&v1.CustomResourceDefinition{ObjectMeta: metav1.ObjectMeta{Name: "certificates.cert.gardener.cloud"}},
			)

			// when
			result := ReconcileKymaGateway(context.Background(), k8sClient, &apiGateway, resourceListPath)

			// then: gateway always reports False/Pending; controller handles steady-state substitution
			Expect(result.State()).To(Equal(controller.Ready))
			gatewayCond := meta.FindStatusCondition(result.Conditions(), v1alpha1.ConditionTypeKymaGateway)
			Expect(gatewayCond).ToNot(BeNil())
			Expect(gatewayCond.Status).To(Equal(metav1.ConditionTrue))
			Expect(gatewayCond.Reason).To(Equal(v1alpha1.ReasonKymaGatewayReconcileSucceeded))
			certCond := meta.FindStatusCondition(result.Conditions(), v1alpha1.ConditionTypeCertificate)
			Expect(certCond).ToNot(BeNil())
			Expect(certCond.Status).To(Equal(metav1.ConditionFalse))
			Expect(certCond.Reason).To(Equal(v1alpha1.ReasonCertificateReconcilePending))
		})

		It("Should report DNSEntryPending when a recreated CR finds the previous DNSEntry still being deleted", func() {
			// given: a fresh (not yet Ready) CR and the old DNSEntry still held by Gardener's finalizer,
			// which keeps its last Ready state while being deleted
			apiGateway := getApiGateway(true)
			cm := getTestShootInfo()
			igwService := getTestIstioIngressGatewayIpBasedService()
			cert := getTestCertificate(certv1alpha1.StateReady)
			dnsEntry := getTestDnsEntry(dnsv1alpha1.StateReady)
			now := metav1.Now()
			dnsEntry.DeletionTimestamp = &now
			dnsEntry.Finalizers = []string{"garden.dns.gardener.cloud/compound"}

			k8sClient := createFakeClient(&apiGateway, &cm, &igwService, &cert, &dnsEntry,
				&v1.CustomResourceDefinition{ObjectMeta: metav1.ObjectMeta{Name: "dnsentries.dns.gardener.cloud"}},
				&v1.CustomResourceDefinition{ObjectMeta: metav1.ObjectMeta{Name: "certificates.cert.gardener.cloud"}},
			)

			// when
			result := ReconcileKymaGateway(context.Background(), k8sClient, &apiGateway, resourceListPath)

			// then: the DNS condition is pending, so the controller reports Processing and requeues
			// until the old entry is gone and a new one is created
			Expect(result.State()).To(Equal(controller.Ready))
			dnsCond := meta.FindStatusCondition(result.Conditions(), v1alpha1.ConditionTypeDNSEntry)
			Expect(dnsCond).ToNot(BeNil())
			Expect(dnsCond.Status).To(Equal(metav1.ConditionFalse))
			Expect(dnsCond.Reason).To(Equal(v1alpha1.ReasonDNSEntryReconcilePending))
		})

		It("Should report Error when the Certificate is in Error state", func() {
			// given
			apiGateway := getApiGateway(true)
			cm := getTestShootInfo()
			igwService := getTestIstioIngressGatewayIpBasedService()
			cert := getTestCertificate(certv1alpha1.StateError)
			dnsEntry := getTestDnsEntry(dnsv1alpha1.StateReady)

			k8sClient := createFakeClient(&apiGateway, &cm, &igwService, &cert, &dnsEntry,
				&v1.CustomResourceDefinition{ObjectMeta: metav1.ObjectMeta{Name: "dnsentries.dns.gardener.cloud"}},
				&v1.CustomResourceDefinition{ObjectMeta: metav1.ObjectMeta{Name: "certificates.cert.gardener.cloud"}},
			)

			// when
			result := ReconcileKymaGateway(context.Background(), k8sClient, &apiGateway, resourceListPath)

			// then
			Expect(result.State()).To(Equal(controller.Error))
		})

		It("Should report Processing when the DNSEntry is not yet ready and the CR is not already Ready", func() {
			// given
			apiGateway := getApiGateway(true)
			cm := getTestShootInfo()
			igwService := getTestIstioIngressGatewayIpBasedService()
			cert := getTestCertificate(certv1alpha1.StateReady)
			dnsEntry := getTestDnsEntry(dnsv1alpha1.StatePending)

			k8sClient := createFakeClient(&apiGateway, &cm, &igwService, &cert, &dnsEntry,
				&v1.CustomResourceDefinition{ObjectMeta: metav1.ObjectMeta{Name: "dnsentries.dns.gardener.cloud"}},
				&v1.CustomResourceDefinition{ObjectMeta: metav1.ObjectMeta{Name: "certificates.cert.gardener.cloud"}},
			)

			// when
			result := ReconcileKymaGateway(context.Background(), k8sClient, &apiGateway, resourceListPath)

			// then
			Expect(result.State()).To(Equal(controller.Ready))
			gatewayCond := meta.FindStatusCondition(result.Conditions(), v1alpha1.ConditionTypeKymaGateway)
			Expect(gatewayCond).ToNot(BeNil())
			Expect(gatewayCond.Status).To(Equal(metav1.ConditionTrue))
			Expect(gatewayCond.Reason).To(Equal(v1alpha1.ReasonKymaGatewayReconcileSucceeded))
			dnsCond := meta.FindStatusCondition(result.Conditions(), v1alpha1.ConditionTypeDNSEntry)
			Expect(dnsCond).ToNot(BeNil())
			Expect(dnsCond.Status).To(Equal(metav1.ConditionFalse))
			Expect(dnsCond.Reason).To(Equal(v1alpha1.ReasonDNSEntryReconcilePending))
		})

		It("Should report Error when the DNSEntry is in Error state", func() {
			// given
			apiGateway := getApiGateway(true)
			cm := getTestShootInfo()
			igwService := getTestIstioIngressGatewayIpBasedService()
			cert := getTestCertificate(certv1alpha1.StateReady)
			dnsEntry := getTestDnsEntry(dnsv1alpha1.StateError)

			k8sClient := createFakeClient(&apiGateway, &cm, &igwService, &cert, &dnsEntry,
				&v1.CustomResourceDefinition{ObjectMeta: metav1.ObjectMeta{Name: "dnsentries.dns.gardener.cloud"}},
				&v1.CustomResourceDefinition{ObjectMeta: metav1.ObjectMeta{Name: "certificates.cert.gardener.cloud"}},
			)

			// when
			result := ReconcileKymaGateway(context.Background(), k8sClient, &apiGateway, resourceListPath)

			// then
			Expect(result.State()).To(Equal(controller.Error))
			dnsCond := meta.FindStatusCondition(result.Conditions(), v1alpha1.ConditionTypeDNSEntry)
			Expect(dnsCond).ToNot(BeNil())
			Expect(dnsCond.Status).To(Equal(metav1.ConditionFalse))
			Expect(dnsCond.Reason).To(Equal(v1alpha1.ReasonDNSEntryReconcileFailed))
		})

		It("Should report Error for both DNS and Certificate when both are in Error state", func() {
			// given
			apiGateway := getApiGateway(true)
			cm := getTestShootInfo()
			igwService := getTestIstioIngressGatewayIpBasedService()
			cert := getTestCertificate(certv1alpha1.StateError)
			dnsEntry := getTestDnsEntry(dnsv1alpha1.StateError)

			k8sClient := createFakeClient(&apiGateway, &cm, &igwService, &cert, &dnsEntry,
				&v1.CustomResourceDefinition{ObjectMeta: metav1.ObjectMeta{Name: "dnsentries.dns.gardener.cloud"}},
				&v1.CustomResourceDefinition{ObjectMeta: metav1.ObjectMeta{Name: "certificates.cert.gardener.cloud"}},
			)

			// when
			result := ReconcileKymaGateway(context.Background(), k8sClient, &apiGateway, resourceListPath)

			// then
			Expect(result.State()).To(Equal(controller.Error))
			dnsCond := meta.FindStatusCondition(result.Conditions(), v1alpha1.ConditionTypeDNSEntry)
			Expect(dnsCond).ToNot(BeNil())
			Expect(dnsCond.Status).To(Equal(metav1.ConditionFalse))
			Expect(dnsCond.Reason).To(Equal(v1alpha1.ReasonDNSEntryReconcileFailed))
			certCond := meta.FindStatusCondition(result.Conditions(), v1alpha1.ConditionTypeCertificate)
			Expect(certCond).ToNot(BeNil())
			Expect(certCond.Status).To(Equal(metav1.ConditionFalse))
			Expect(certCond.Reason).To(Equal(v1alpha1.ReasonCertificateReconcileFailed))
		})

		It("Should not create gateway when Spec doesn't contain EnableKymaGateway flag", func() {
			// given
			apiGateway := v1alpha1.APIGateway{
				ObjectMeta: metav1.ObjectMeta{
					Name: "test",
				},
			}
			cm := getTestShootInfo()

			k8sClient := createFakeClient(&apiGateway, &cm)

			// when
			result := ReconcileKymaGateway(context.Background(), k8sClient, &apiGateway, resourceListPath)

			// then
			Expect(result.NestedError()).To(BeNil())
			Expect(result.IsReady()).To(BeTrue())

			created := v1alpha3.Gateway{}
			err := k8sClient.Get(context.Background(), client.ObjectKey{Name: KymaGatewayName, Namespace: KymaGatewayNamespace}, &created)
			Expect(errors.IsNotFound(err)).To(BeTrue())

			Expect(meta.FindStatusCondition(result.Conditions(), v1alpha1.ConditionTypeKymaGateway)).To(BeNil())
		})

		It("Should not create gateway when EnableKymaGateway is false", func() {
			// given
			apiGateway := getApiGateway(false)
			cm := getTestShootInfo()

			k8sClient := createFakeClient(&apiGateway, &cm)

			// when
			result := ReconcileKymaGateway(context.Background(), k8sClient, &apiGateway, resourceListPath)

			// then
			Expect(result.NestedError()).To(BeNil())
			Expect(result.IsReady()).To(BeTrue())

			created := v1alpha3.Gateway{}
			err := k8sClient.Get(context.Background(), client.ObjectKey{Name: KymaGatewayName, Namespace: KymaGatewayNamespace}, &created)
			Expect(errors.IsNotFound(err)).To(BeTrue())

			Expect(meta.FindStatusCondition(result.Conditions(), v1alpha1.ConditionTypeKymaGateway)).To(BeNil())
		})

		It("Should delete Kyma Gateway, Virtual Service, DNSEntry and Certificate and finalizer when shoot-info exists and EnableKymaGateway is updated to false and finalizer is set", func() {
			result := testShouldDeleteKymaGatewayResources(func(gw v1alpha1.APIGateway) v1alpha1.APIGateway {
				gw.Spec.EnableKymaGateway = ptr.To(false)
				return gw
			}, controller.Ready, BeTrue(), Not(ContainElement(KymaGatewayFinalizer)))

			Expect(meta.FindStatusCondition(result.Conditions(), v1alpha1.ConditionTypeKymaGateway)).To(BeNil())
		})

		It("Should delete Kyma Gateway, Virtual Service, DNSEntry and Certificate and finalizer when shoot-info exists and EnableKymaGateway is removed and finalizer is set in updated APIGateway", func() {
			result := testShouldDeleteKymaGatewayResources(func(gw v1alpha1.APIGateway) v1alpha1.APIGateway {
				gw.Spec.EnableKymaGateway = nil
				return gw
			}, controller.Ready, BeTrue(), Not(ContainElement(KymaGatewayFinalizer)))

			Expect(meta.FindStatusCondition(result.Conditions(), v1alpha1.ConditionTypeKymaGateway)).To(BeNil())
		})

		It("Should not delete Kyma Gateway, Virtual Service, DNSEntry and Certificate and finalizer when EnableKymaGateway is updated to false but there is blocking APIRule", func() {
			apiRule := getApiRule(KymaGatewayFullName)
			result := testShouldDeleteKymaGatewayResources(func(gw v1alpha1.APIGateway) v1alpha1.APIGateway {
				gw.Spec.EnableKymaGateway = ptr.To(false)
				return gw
			}, controller.Warning, BeFalse(), ContainElement(KymaGatewayFinalizer), &apiRule)

			Expect(result.NestedError().Error()).To(Equal("could not delete Kyma Gateway since there are 1 custom resource(s) present that block its deletion"))
			Expect(result.Description()).To(Equal("There are custom resources that block the deletion of Kyma Gateway. Please take a look at kyma-system/api-gateway-controller-manager logs to see more information about the warning"))
			gatewayCond := meta.FindStatusCondition(result.Conditions(), v1alpha1.ConditionTypeKymaGateway)
			Expect(gatewayCond).ToNot(BeNil())
			Expect(gatewayCond.Status).To(Equal(metav1.ConditionFalse))
			Expect(gatewayCond.Reason).To(Equal("KymaGatewayDeletionBlocked"))
			Expect(gatewayCond.Message).To(Equal("Kyma Gateway deletion blocked because of the existing custom resources: api-rule"))
		})

		It("Should not delete Kyma Gateway, Virtual Service, DNSEntry and Certificate and finalizer when EnableKymaGateway is updated to false but there is blocking VirtualService", func() {
			vs := getVirtualService(KymaGatewayFullName)
			result := testShouldDeleteKymaGatewayResources(func(gw v1alpha1.APIGateway) v1alpha1.APIGateway {
				gw.Spec.EnableKymaGateway = ptr.To(false)
				return gw
			}, controller.Warning, BeFalse(), ContainElement(KymaGatewayFinalizer), &vs)

			Expect(result.NestedError().Error()).To(Equal("could not delete Kyma Gateway since there are 1 custom resource(s) present that block its deletion"))
			Expect(result.Description()).To(Equal("There are custom resources that block the deletion of Kyma Gateway. Please take a look at kyma-system/api-gateway-controller-manager logs to see more information about the warning"))
			gatewayCond2 := meta.FindStatusCondition(result.Conditions(), v1alpha1.ConditionTypeKymaGateway)
			Expect(gatewayCond2).ToNot(BeNil())
			Expect(gatewayCond2.Status).To(Equal(metav1.ConditionFalse))
			Expect(gatewayCond2.Reason).To(Equal("KymaGatewayDeletionBlocked"))
			Expect(gatewayCond2.Message).To(Equal("Kyma Gateway deletion blocked because of the existing custom resources: virtual-service"))
		})

		It("Should keep the finalizer and report Deleting while the kyma-gateway DNSEntry is still being deleted on CR deletion", func() {
			// given: CR being deleted, and the DNSEntry still held by Gardener's finalizer so it
			// stays present (in deletion) after the delete request
			apiGateway := getApiGateway(true, KymaGatewayFinalizer)
			now := metav1.Now()
			apiGateway.DeletionTimestamp = &now
			cm := getTestShootInfo()
			igwService := getTestIstioIngressGatewayIpBasedService()
			dnsEntry := getTestDnsEntry(dnsv1alpha1.StateReady)
			dnsEntry.Finalizers = []string{"garden.dns.gardener.cloud/compound"}

			k8sClient := createFakeClient(&apiGateway, &cm, &igwService, &dnsEntry,
				&v1.CustomResourceDefinition{ObjectMeta: metav1.ObjectMeta{Name: "dnsentries.dns.gardener.cloud"}},
				&v1.CustomResourceDefinition{ObjectMeta: metav1.ObjectMeta{Name: "certificates.cert.gardener.cloud"}},
			)

			// when
			result := ReconcileKymaGateway(context.Background(), k8sClient, &apiGateway, resourceListPath)

			// then: deletion is not finished, so the CR is Deleting and keeps the finalizer
			Expect(result.State()).To(Equal(controller.Deleting))
			Expect(result.Description()).To(ContainSubstring("kyma-gateway DNSEntry"))
			Expect(apiGateway.GetFinalizers()).To(ContainElement(KymaGatewayFinalizer))

			readyCond := meta.FindStatusCondition(result.Conditions(), v1alpha1.ConditionTypeReady)
			Expect(readyCond).ToNot(BeNil())
			Expect(readyCond.Status).To(Equal(metav1.ConditionFalse))
			Expect(readyCond.Reason).To(Equal(v1alpha1.ReasonDeletionProgressing))

			progressingCond := meta.FindStatusCondition(result.Conditions(), v1alpha1.ConditionTypeDeletionProgressing)
			Expect(progressingCond).ToNot(BeNil())
			Expect(progressingCond.Status).To(Equal(metav1.ConditionTrue))
			Expect(progressingCond.Reason).To(Equal(v1alpha1.ReasonDeletionProgressing))

			// No DNSReady condition is written while the entry is being deleted, in particular not a failure.
			Expect(meta.FindStatusCondition(result.Conditions(), v1alpha1.ConditionTypeDNSEntry)).To(BeNil())
		})

		It("Should finish the deletion once Gardener has removed the kyma-gateway DNSEntry", func() {
			// given: a fully reconciled gateway whose DNSEntry carries Gardener's finalizer
			apiGateway := getApiGateway(true, KymaGatewayFinalizer)
			cm := getTestShootInfo()
			igwService := getTestIstioIngressGatewayIpBasedService()
			cert := getTestCertificate(certv1alpha1.StateReady)
			dnsEntry := getTestDnsEntry(dnsv1alpha1.StateReady)
			dnsEntry.Finalizers = []string{"garden.dns.gardener.cloud/compound"}

			k8sClient := createFakeClient(&apiGateway, &cm, &igwService, &cert, &dnsEntry,
				&v1.CustomResourceDefinition{ObjectMeta: metav1.ObjectMeta{Name: "dnsentries.dns.gardener.cloud"}},
				&v1.CustomResourceDefinition{ObjectMeta: metav1.ObjectMeta{Name: "certificates.cert.gardener.cloud"}},
			)
			Expect(ReconcileKymaGateway(context.Background(), k8sClient, &apiGateway, resourceListPath).IsReady()).To(BeTrue())

			gatewayKey := client.ObjectKey{Name: KymaGatewayName, Namespace: KymaGatewayNamespace}
			certKey := client.ObjectKey{Name: kymaGatewayCertificateName, Namespace: certificateDefaultNamespace}
			vsKey := client.ObjectKey{Name: kymaGatewayVirtualServiceName, Namespace: kymaGatewayVirtualServiceNamespace}
			dnsKey := client.ObjectKey{Name: kymaGatewayDnsEntryName, Namespace: kymaGatewayDnsEntryNamespace}
			crKey := client.ObjectKey{Name: apiGateway.Name}

			Expect(k8sClient.Delete(context.Background(), &apiGateway)).To(Succeed())
			Expect(k8sClient.Get(context.Background(), crKey, &apiGateway)).To(Succeed())

			By("first pass: the DNSEntry is still being deleted")
			result := ReconcileKymaGateway(context.Background(), k8sClient, &apiGateway, resourceListPath)
			Expect(result.State()).To(Equal(controller.Deleting))

			Expect(k8sClient.Get(context.Background(), crKey, &apiGateway)).To(Succeed())
			Expect(apiGateway.GetFinalizers()).To(ContainElement(KymaGatewayFinalizer))

			var entry dnsv1alpha1.DNSEntry
			Expect(k8sClient.Get(context.Background(), dnsKey, &entry)).To(Succeed())
			Expect(entry.DeletionTimestamp.IsZero()).To(BeFalse())

			// The rest of the gateway is only torn down once the DNSEntry is gone.
			Expect(k8sClient.Get(context.Background(), gatewayKey, &v1alpha3.Gateway{})).To(Succeed())
			Expect(k8sClient.Get(context.Background(), certKey, &certv1alpha1.Certificate{})).To(Succeed())
			Expect(k8sClient.Get(context.Background(), vsKey, &networkingv1beta1.VirtualService{})).To(Succeed())

			By("Gardener removes its finalizer, which deletes the DNSEntry")
			entry.Finalizers = nil
			Expect(k8sClient.Update(context.Background(), &entry)).To(Succeed())
			Expect(errors.IsNotFound(k8sClient.Get(context.Background(), dnsKey, &dnsv1alpha1.DNSEntry{}))).To(BeTrue())

			By("second pass: the deletion completes")
			result = ReconcileKymaGateway(context.Background(), k8sClient, &apiGateway, resourceListPath)
			Expect(result.NestedError()).ToNot(HaveOccurred())
			Expect(result.IsReady()).To(BeTrue())

			// KymaGatewayFinalizer was the CR's last finalizer, so removing it lets the CR go.
			Expect(errors.IsNotFound(k8sClient.Get(context.Background(), crKey, &v1alpha1.APIGateway{}))).To(BeTrue())
			Expect(errors.IsNotFound(k8sClient.Get(context.Background(), gatewayKey, &v1alpha3.Gateway{}))).To(BeTrue())
			Expect(errors.IsNotFound(k8sClient.Get(context.Background(), certKey, &certv1alpha1.Certificate{}))).To(BeTrue())
			Expect(errors.IsNotFound(k8sClient.Get(context.Background(), vsKey, &networkingv1beta1.VirtualService{}))).To(BeTrue())
		})

		It("Should not wait on the kyma-gateway DNSEntry when the gateway is only disabled (CR stays)", func() {
			// given: gateway disabled (CR not being deleted), DNSEntry still held by Gardener's finalizer.
			// Disable must not park the CR in a non-Ready state waiting for the entry — only CR deletion does.
			apiGateway := getApiGateway(false, KymaGatewayFinalizer)
			cm := getTestShootInfo()
			igwService := getTestIstioIngressGatewayIpBasedService()
			dnsEntry := getTestDnsEntry(dnsv1alpha1.StateReady)
			dnsEntry.Finalizers = []string{"garden.dns.gardener.cloud/compound"}

			k8sClient := createFakeClient(&apiGateway, &cm, &igwService, &dnsEntry,
				&v1.CustomResourceDefinition{ObjectMeta: metav1.ObjectMeta{Name: "dnsentries.dns.gardener.cloud"}},
				&v1.CustomResourceDefinition{ObjectMeta: metav1.ObjectMeta{Name: "certificates.cert.gardener.cloud"}},
			)

			// when
			result := ReconcileKymaGateway(context.Background(), k8sClient, &apiGateway, resourceListPath)

			// then: reconciliation completes as before and removes the gateway finalizer
			Expect(result.NestedError()).ToNot(HaveOccurred())
			Expect(result.IsReady()).To(BeTrue())

			stored := v1alpha1.APIGateway{}
			Expect(k8sClient.Get(context.Background(), client.ObjectKey{Name: apiGateway.Name}, &stored)).To(Succeed())
			Expect(stored.GetFinalizers()).ToNot(ContainElement(KymaGatewayFinalizer))

			// the DNSEntry deletion was requested, just not awaited
			entry := dnsv1alpha1.DNSEntry{}
			Expect(k8sClient.Get(context.Background(), client.ObjectKey{Name: kymaGatewayDnsEntryName, Namespace: kymaGatewayDnsEntryNamespace}, &entry)).To(Succeed())
			Expect(entry.DeletionTimestamp.IsZero()).To(BeFalse())
		})
	})
})

func testShouldDeleteKymaGatewayNonGardenerResources(updateApiGateway func(gw v1alpha1.APIGateway) v1alpha1.APIGateway, state controller.State, nfMatcher types.GomegaMatcher, fMatcher types.GomegaMatcher, objs ...client.Object) controller.Status {
	// given
	apiGateway := getApiGateway(true, KymaGatewayFinalizer)
	objs = append(objs, &apiGateway)

	k8sClient := createFakeClient(objs...)
	initialResult := ReconcileKymaGateway(context.Background(), k8sClient, &apiGateway, resourceListPath)
	Expect(initialResult.NestedError()).To(BeNil())
	Expect(initialResult.IsReady()).To(BeTrue())
	kymaGateway := v1alpha3.Gateway{}
	Expect(k8sClient.Get(context.Background(), client.ObjectKey{Name: KymaGatewayName, Namespace: KymaGatewayNamespace}, &kymaGateway)).Should(Succeed())

	apiGateway = updateApiGateway(apiGateway)

	// when
	result := ReconcileKymaGateway(context.Background(), k8sClient, &apiGateway, resourceListPath)

	// then
	Expect(result.State()).To(Equal(state))

	By("Validating that Gateway is deleted")
	err := k8sClient.Get(context.Background(), client.ObjectKey{Name: KymaGatewayName, Namespace: KymaGatewayNamespace}, &kymaGateway)
	Expect(errors.IsNotFound(err)).To(nfMatcher)

	By("Validating that Certificate Secret is deleted")
	s := corev1.Secret{}
	err = k8sClient.Get(context.Background(), client.ObjectKey{Name: kymaGatewayCertSecretName, Namespace: certificateDefaultNamespace}, &s)
	Expect(errors.IsNotFound(err)).To(nfMatcher)

	By("Validating that istio-healthz Virtual Service is deleted")
	vs := networkingv1beta1.VirtualService{}
	err = k8sClient.Get(context.Background(), client.ObjectKey{Name: kymaGatewayVirtualServiceName, Namespace: kymaGatewayVirtualServiceNamespace}, &vs)
	Expect(errors.IsNotFound(err)).To(nfMatcher)

	By("Validating that finalizer is removed")
	Expect(k8sClient.Get(context.Background(), client.ObjectKey{Name: apiGateway.Name}, &apiGateway)).To(Succeed())
	Expect(apiGateway.GetFinalizers()).To(fMatcher)

	return result
}

func testShouldDeleteKymaGatewayResources(updateApiGateway func(gw v1alpha1.APIGateway) v1alpha1.APIGateway, state controller.State, nfMatcher types.GomegaMatcher, fMatcher types.GomegaMatcher, objs ...client.Object) controller.Status {
	// given
	apiGateway := getApiGateway(true, KymaGatewayFinalizer)
	objs = append(objs, &apiGateway)

	cm := getTestShootInfo()
	igwService := getTestIstioIngressGatewayIpBasedService()
	readyCert := getTestCertificate(certv1alpha1.StateReady)
	readyDnsEntry := getTestDnsEntry(dnsv1alpha1.StateReady)
	objs = append(objs, &cm, &igwService, &readyCert, &readyDnsEntry,
		&v1.CustomResourceDefinition{ObjectMeta: metav1.ObjectMeta{Name: "dnsentries.dns.gardener.cloud"}},
		&v1.CustomResourceDefinition{ObjectMeta: metav1.ObjectMeta{Name: "certificates.cert.gardener.cloud"}})

	k8sClient := createFakeClient(objs...)
	initialResult := ReconcileKymaGateway(context.Background(), k8sClient, &apiGateway, resourceListPath)
	Expect(initialResult.NestedError()).To(BeNil())
	Expect(initialResult.IsReady()).To(BeTrue())
	kymaGateway := v1alpha3.Gateway{}
	Expect(k8sClient.Get(context.Background(), client.ObjectKey{Name: KymaGatewayName, Namespace: KymaGatewayNamespace}, &kymaGateway)).Should(Succeed())

	apiGateway = updateApiGateway(apiGateway)

	// when
	result := ReconcileKymaGateway(context.Background(), k8sClient, &apiGateway, resourceListPath)

	// then
	Expect(result.State()).To(Equal(state))

	By("Validating that Gateway is deleted")
	err := k8sClient.Get(context.Background(), client.ObjectKey{Name: KymaGatewayName, Namespace: KymaGatewayNamespace}, &kymaGateway)
	Expect(errors.IsNotFound(err)).To(nfMatcher)

	By("Validating that DNSEntry is deleted")
	dnsEntry := dnsv1alpha1.DNSEntry{}
	err = k8sClient.Get(context.Background(), client.ObjectKey{Name: kymaGatewayDnsEntryName, Namespace: kymaGatewayDnsEntryNamespace}, &dnsEntry)
	Expect(errors.IsNotFound(err)).To(nfMatcher)

	By("Validating that Certificate is deleted")
	cert := certv1alpha1.Certificate{}
	err = k8sClient.Get(context.Background(), client.ObjectKey{Name: kymaGatewayCertificateName, Namespace: certificateDefaultNamespace}, &cert)
	Expect(errors.IsNotFound(err)).To(nfMatcher)

	By("Validating that istio-healthz Virtual Service is deleted")
	vs := networkingv1beta1.VirtualService{}
	err = k8sClient.Get(context.Background(), client.ObjectKey{Name: kymaGatewayVirtualServiceName, Namespace: kymaGatewayVirtualServiceNamespace}, &vs)
	Expect(errors.IsNotFound(err)).To(nfMatcher)

	By("Validating that finalizer is removed")
	Expect(k8sClient.Get(context.Background(), client.ObjectKey{Name: apiGateway.Name}, &apiGateway)).To(Succeed())
	Expect(apiGateway.GetFinalizers()).To(fMatcher)

	return result
}

func getApiGateway(enableKymaGateway bool, finalizers ...string) v1alpha1.APIGateway {
	return v1alpha1.APIGateway{
		ObjectMeta: metav1.ObjectMeta{
			Name:       "test",
			Finalizers: finalizers,
		},
		Spec: v1alpha1.APIGatewaySpec{
			EnableKymaGateway: ptr.To(enableKymaGateway),
		},
	}
}

func getTestIstioIngressGatewayIpBasedService() corev1.Service {
	return corev1.Service{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "istio-ingressgateway",
			Namespace: "istio-system",
		},
		Spec: corev1.ServiceSpec{
			ClusterIP: "10.43.158.160",
		}, Status: corev1.ServiceStatus{
			LoadBalancer: corev1.LoadBalancerStatus{
				Ingress: []corev1.LoadBalancerIngress{
					{
						IP: testIstioIngressGatewayLoadBalancerIp,
					},
				},
			},
		},
	}
}

func getTestShootInfo() corev1.ConfigMap {
	return corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "shoot-info",
			Namespace: "kube-system",
		},
		Data: map[string]string{
			"domain": "some.gardener.domain",
		},
	}
}

func getTestCertificate(state string) certv1alpha1.Certificate {
	return certv1alpha1.Certificate{
		ObjectMeta: metav1.ObjectMeta{
			Name:      kymaGatewayCertificateName,
			Namespace: certificateDefaultNamespace,
		},
		Status: certv1alpha1.CertificateStatus{State: state},
	}
}

func getTestDnsEntry(state string) dnsv1alpha1.DNSEntry {
	return dnsv1alpha1.DNSEntry{
		ObjectMeta: metav1.ObjectMeta{
			Name:      kymaGatewayDnsEntryName,
			Namespace: kymaGatewayDnsEntryNamespace,
		},
		Status: dnsv1alpha1.DNSEntryStatus{State: state},
	}
}

func getApiRule(gateway string) gatewayv1beta1.APIRule {
	return gatewayv1beta1.APIRule{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "api-rule",
			Namespace: "default",
		},
		Spec: gatewayv1beta1.APIRuleSpec{
			Gateway: &gateway,
		},
	}
}

func getVirtualService(gateway string) networkingv1beta1.VirtualService {
	return networkingv1beta1.VirtualService{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "virtual-service",
			Namespace: "default",
		},
		Spec: istioapiv1beta1.VirtualService{
			Gateways: []string{gateway},
		},
	}
}
