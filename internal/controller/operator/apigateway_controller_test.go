package operator

import (
	"context"
	goerrors "errors"
	"fmt"
	"os"
	"time"

	dnsv1alpha1 "github.com/gardener/external-dns-management/pkg/apis/dns/v1alpha1"
	"github.com/go-logr/logr"
	gatewayv1beta1 "github.com/kyma-project/api-gateway/apis/gateway/v1beta1"
	operatorv1alpha1 "github.com/kyma-project/api-gateway/apis/operator/v1alpha1"
	"github.com/kyma-project/api-gateway/internal/reconciliations/gateway"
	oryv1alpha1 "github.com/kyma-project/api-gateway/internal/types/ory/oathkeeper-maester/api/v1alpha1"
	corev1 "k8s.io/api/core/v1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	. "github.com/onsi/gomega/gstruct"
)

var _ = Describe("API-Gateway Controller", func() {
	BeforeEach(func() {
		Expect(os.Setenv("oathkeeper", "oathkeeper:latest")).To(Succeed())
		Expect(os.Setenv("oathkeeper-maester", "oathkeeper:latest")).To(Succeed())
		Expect(os.Setenv("busybox", "busybox:latest")).To(Succeed())
	})

	AfterEach(func() {
		Expect(os.Unsetenv("oathkeeper")).To(Succeed())
		Expect(os.Unsetenv("oathkeeper-maester")).To(Succeed())
		Expect(os.Unsetenv("busybox")).To(Succeed())
	})

	Context("Reconcile", func() {
		It("Should requeue if the reconciliation was successful", func() {
			// given
			apiGatewayCR := &operatorv1alpha1.APIGateway{
				ObjectMeta: metav1.ObjectMeta{
					Name:       apiGatewayCRName,
					Namespace:  testNamespace,
					Finalizers: []string{ApiGatewayFinalizer},
				},
			}

			c := createFakeClient(apiGatewayCR)
			agr := &APIGatewayReconciler{
				Client:               c,
				Scheme:               getTestScheme(),
				log:                  logr.Discard(),
				oathkeeperReconciler: oathkeeperReconcilerWithoutVerification{},
			}

			// when
			result, err := agr.Reconcile(context.Background(), reconcile.Request{NamespacedName: types.NamespacedName{Namespace: testNamespace, Name: apiGatewayCRName}})

			// then
			Expect(err).ShouldNot(HaveOccurred())
			Expect(result).Should(Equal(reconcile.Result{
				RequeueAfter: defaultApiGatewayReconciliationInterval,
			}))
		})

		It("Should not return an error when CR was not found", func() {
			// given
			c := createFakeClient()
			agr := &APIGatewayReconciler{
				Client:               c,
				Scheme:               getTestScheme(),
				log:                  logr.Discard(),
				oathkeeperReconciler: oathkeeperReconcilerWithoutVerification{},
			}

			// when
			result, err := agr.Reconcile(context.Background(), reconcile.Request{NamespacedName: types.NamespacedName{Namespace: testNamespace, Name: apiGatewayCRName}})

			// then
			Expect(err).ShouldNot(HaveOccurred())
			Expect(result).Should(Equal(reconcile.Result{}))
		})

		It("Should add finalizer when API-Gateway CR is not marked for deletion", func() {
			// given
			apiGatewayCR := &operatorv1alpha1.APIGateway{
				ObjectMeta: metav1.ObjectMeta{
					Name:      apiGatewayCRName,
					Namespace: testNamespace,
				},
			}

			c := createFakeClient(apiGatewayCR)
			agr := &APIGatewayReconciler{
				Client:               c,
				Scheme:               getTestScheme(),
				log:                  logr.Discard(),
				oathkeeperReconciler: oathkeeperReconcilerWithoutVerification{},
			}

			// when
			result, err := agr.Reconcile(context.Background(), reconcile.Request{NamespacedName: types.NamespacedName{Namespace: testNamespace, Name: apiGatewayCRName}})

			// then
			Expect(err).ShouldNot(HaveOccurred())
			Expect(result).Should(Equal(reconcile.Result{
				RequeueAfter: defaultApiGatewayReconciliationInterval,
			}))

			Expect(c.Get(context.Background(), client.ObjectKeyFromObject(apiGatewayCR), apiGatewayCR)).Should(Succeed())
			Expect(apiGatewayCR.GetObjectMeta().GetFinalizers()).To(ContainElement(ApiGatewayFinalizer))
		})

		It("Should set status to Ready and add condition when API-Gateway reconciliation succeed", func() {
			// given
			apiGatewayCR := &operatorv1alpha1.APIGateway{
				ObjectMeta: metav1.ObjectMeta{
					Name:       apiGatewayCRName,
					Namespace:  testNamespace,
					Finalizers: []string{ApiGatewayFinalizer},
				},
			}

			c := createFakeClient(apiGatewayCR)
			agr := &APIGatewayReconciler{
				Client:               c,
				Scheme:               getTestScheme(),
				log:                  logr.Discard(),
				oathkeeperReconciler: oathkeeperReconcilerWithoutVerification{},
			}

			// when
			result, err := agr.Reconcile(context.Background(), reconcile.Request{NamespacedName: types.NamespacedName{Namespace: testNamespace, Name: apiGatewayCRName}})

			// then
			Expect(err).ShouldNot(HaveOccurred())
			Expect(result).Should(Equal(reconcile.Result{
				RequeueAfter: defaultApiGatewayReconciliationInterval,
			}))

			Expect(c.Get(context.Background(), client.ObjectKeyFromObject(apiGatewayCR), apiGatewayCR)).Should(Succeed())
			Expect(apiGatewayCR.Status.State).Should(Equal(operatorv1alpha1.Ready))
			Expect(apiGatewayCR.Status.Conditions).To(ContainElement(MatchFields(IgnoreExtras, Fields{
				"Type":   Equal(operatorv1alpha1.ConditionTypeReady),
				"Status": Equal(metav1.ConditionTrue),
			})))
		})

		It("Should mark Kyma Gateway and NetworkPolicy conditions as disabled when the features are turned off", func() {
			// given
			apiGatewayCR := &operatorv1alpha1.APIGateway{
				ObjectMeta: metav1.ObjectMeta{
					Name:       apiGatewayCRName,
					Namespace:  testNamespace,
					Finalizers: []string{ApiGatewayFinalizer},
				},
				Spec: operatorv1alpha1.APIGatewaySpec{
					EnableKymaGateway:      new(bool),
					NetworkPoliciesEnabled: new(bool),
				},
			}

			c := createFakeClient(apiGatewayCR)
			agr := &APIGatewayReconciler{
				Client:               c,
				Scheme:               getTestScheme(),
				log:                  logr.Discard(),
				oathkeeperReconciler: oathkeeperReconcilerWithoutVerification{},
			}

			// when
			result, err := agr.Reconcile(context.Background(), reconcile.Request{NamespacedName: types.NamespacedName{Namespace: testNamespace, Name: apiGatewayCRName}})

			// then
			Expect(err).ShouldNot(HaveOccurred())
			Expect(result).Should(Equal(reconcile.Result{RequeueAfter: defaultApiGatewayReconciliationInterval}))

			Expect(c.Get(context.Background(), client.ObjectKeyFromObject(apiGatewayCR), apiGatewayCR)).Should(Succeed())
			Expect(apiGatewayCR.Status.State).Should(Equal(operatorv1alpha1.Ready))

			gatewayCond := apimeta.FindStatusCondition(apiGatewayCR.Status.Conditions, operatorv1alpha1.ConditionTypeKymaGateway)
			Expect(gatewayCond).To(BeNil())

			networkCond := apimeta.FindStatusCondition(apiGatewayCR.Status.Conditions, operatorv1alpha1.ConditionTypeNetworkPolicy)
			Expect(networkCond).To(BeNil())
		})

		It("Should set Ready=False/OathkeeperReconcileFailed when Oathkeeper reconciliation fails", func() {
			// given
			apiGatewayCR := &operatorv1alpha1.APIGateway{
				ObjectMeta: metav1.ObjectMeta{
					Name:       apiGatewayCRName,
					Namespace:  testNamespace,
					Finalizers: []string{ApiGatewayFinalizer},
				},
				Spec: operatorv1alpha1.APIGatewaySpec{
					EnableKymaGateway:      new(bool),
					NetworkPoliciesEnabled: new(bool),
				},
			}

			c := createFakeClient(apiGatewayCR)
			agr := &APIGatewayReconciler{
				Client:               c,
				Scheme:               getTestScheme(),
				log:                  logr.Discard(),
				oathkeeperReconciler: failingOathkeeperReconciler{},
			}

			// when
			_, err := agr.Reconcile(context.Background(), reconcile.Request{NamespacedName: types.NamespacedName{Namespace: testNamespace, Name: apiGatewayCRName}})

			// then
			Expect(err).Should(HaveOccurred())

			Expect(c.Get(context.Background(), client.ObjectKeyFromObject(apiGatewayCR), apiGatewayCR)).Should(Succeed())
			Expect(apiGatewayCR.Status.State).To(Equal(operatorv1alpha1.Error))

			readyCond := apimeta.FindStatusCondition(apiGatewayCR.Status.Conditions, operatorv1alpha1.ConditionTypeReady)
			Expect(readyCond).ToNot(BeNil())
			Expect(readyCond.Status).To(Equal(metav1.ConditionFalse))
			Expect(readyCond.Reason).To(Equal(operatorv1alpha1.ReasonOathkeeperReconcileFailed))
		})

		It("Should set status Ready on the older APIGateway CR when there are two in the cluster", func() {
			// given
			apiGatewayCR := &operatorv1alpha1.APIGateway{
				ObjectMeta: metav1.ObjectMeta{
					Name:      apiGatewayCRName,
					Namespace: testNamespace,
					UID:       "1",
					// 11 May 2017
					CreationTimestamp: metav1.Unix(1494505756, 0),
				},
			}

			secondApiGatewayCR := &operatorv1alpha1.APIGateway{
				ObjectMeta: metav1.ObjectMeta{
					Name:              "default2",
					Namespace:         testNamespace,
					UID:               "2",
					CreationTimestamp: metav1.Now(),
				},
			}

			c := createFakeClient(apiGatewayCR, secondApiGatewayCR)
			agr := &APIGatewayReconciler{
				Client:               c,
				Scheme:               getTestScheme(),
				log:                  logr.Discard(),
				oathkeeperReconciler: oathkeeperReconcilerWithoutVerification{},
			}

			// when
			result, err := agr.Reconcile(context.Background(), reconcile.Request{NamespacedName: types.NamespacedName{Namespace: testNamespace, Name: apiGatewayCRName}})

			// then
			Expect(err).ToNot(HaveOccurred())
			Expect(result.RequeueAfter).To(Equal(time.Hour * 1))

			Expect(c.Get(context.Background(), client.ObjectKeyFromObject(apiGatewayCR), apiGatewayCR)).Should(Succeed())
			Expect(apiGatewayCR.Status.State).To(Equal(operatorv1alpha1.Ready))
		})

		It("Should set an error status with condition and do not requeue an APIGateway CR when an older APIGateway CR is present", func() {
			// given
			apiGatewayCR := &operatorv1alpha1.APIGateway{
				ObjectMeta: metav1.ObjectMeta{
					Name:      apiGatewayCRName,
					Namespace: testNamespace,
					UID:       "1",
					// 11 May 2017
					CreationTimestamp: metav1.Unix(1494505756, 0),
				},
			}

			secondApiGatewayCR := &operatorv1alpha1.APIGateway{
				ObjectMeta: metav1.ObjectMeta{
					Name:              fmt.Sprintf("%s-2", apiGatewayCRName),
					Namespace:         testNamespace,
					UID:               "2",
					CreationTimestamp: metav1.Now(),
				},
			}

			c := createFakeClient(apiGatewayCR, secondApiGatewayCR)
			agr := &APIGatewayReconciler{
				Client:               c,
				Scheme:               getTestScheme(),
				log:                  logr.Discard(),
				oathkeeperReconciler: oathkeeperReconcilerWithoutVerification{},
			}

			// when
			result, err := agr.Reconcile(context.Background(), reconcile.Request{NamespacedName: types.NamespacedName{Namespace: testNamespace, Name: fmt.Sprintf("%s-2", apiGatewayCRName)}})

			// then
			Expect(err).ToNot(HaveOccurred())
			Expect(result.RequeueAfter).To(Equal(time.Duration(0)))

			Expect(c.Get(context.Background(), client.ObjectKeyFromObject(secondApiGatewayCR), secondApiGatewayCR)).Should(Succeed())
			Expect(secondApiGatewayCR.Status.State).To(Equal(operatorv1alpha1.Warning))
			Expect(secondApiGatewayCR.Status.Description).To(Equal(fmt.Sprintf("stopped APIGateway CR reconciliation: only APIGateway CR %s reconciles the module", apiGatewayCRName)))
			Expect(secondApiGatewayCR.Status.Conditions).To(ContainElement(MatchFields(IgnoreExtras, Fields{
				"Type":   Equal(operatorv1alpha1.ConditionTypeReady),
				"Status": Equal(metav1.ConditionFalse),
			})))

		})

		It("Should set an error status with condition and requeue an APIGateway CR when is unable to list Istio CRs", func() {
			// given
			apiGatewayCR := &operatorv1alpha1.APIGateway{
				ObjectMeta: metav1.ObjectMeta{
					Name:      apiGatewayCRName,
					Namespace: testNamespace,
					UID:       "1",
					// 11 May 2017
					CreationTimestamp: metav1.Unix(1494505756, 0),
				},
			}

			c := createFakeClient(apiGatewayCR)
			fc := &shouldFailClient{c, true}
			agr := &APIGatewayReconciler{
				Client:               fc,
				Scheme:               getTestScheme(),
				log:                  logr.Discard(),
				oathkeeperReconciler: oathkeeperReconcilerWithoutVerification{},
			}

			// when
			result, err := agr.Reconcile(context.Background(), reconcile.Request{NamespacedName: types.NamespacedName{Namespace: testNamespace, Name: apiGatewayCRName}})

			// then
			Expect(err).To(HaveOccurred())
			Expect(result.RequeueAfter).To(Equal(time.Duration(0)))

			Expect(c.Get(context.Background(), client.ObjectKeyFromObject(apiGatewayCR), apiGatewayCR)).Should(Succeed())
			Expect(apiGatewayCR.Status.State).To(Equal(operatorv1alpha1.Error))
			Expect(apiGatewayCR.Status.Description).To(Equal("Unable to list APIGateway CRs"))
			Expect(apiGatewayCR.Status.Conditions).To(ContainElement(MatchFields(IgnoreExtras, Fields{
				"Type":   Equal(operatorv1alpha1.ConditionTypeReady),
				"Status": Equal(metav1.ConditionFalse),
			})))
		})

		It("Should delete API-Gateway CR if there are no blocking resources", func() {
			// given
			now := metav1.NewTime(time.Now())
			apiGatewayCR := &operatorv1alpha1.APIGateway{ObjectMeta: metav1.ObjectMeta{
				Name:              apiGatewayCRName,
				Namespace:         testNamespace,
				DeletionTimestamp: &now,
				Finalizers:        []string{ApiGatewayFinalizer},
			},
			}

			c := createFakeClient(apiGatewayCR)
			agr := &APIGatewayReconciler{
				Client:               c,
				Scheme:               getTestScheme(),
				log:                  logr.Discard(),
				oathkeeperReconciler: oathkeeperReconcilerWithoutVerification{},
			}

			// when
			result, err := agr.Reconcile(context.Background(), reconcile.Request{NamespacedName: types.NamespacedName{Namespace: testNamespace, Name: apiGatewayCRName}})

			// then
			Expect(err).ShouldNot(HaveOccurred())
			Expect(result).Should(Equal(reconcile.Result{}))

			Expect(errors.IsNotFound(c.Get(context.Background(), client.ObjectKeyFromObject(apiGatewayCR), apiGatewayCR))).To(BeTrue())
		})

		It("Should keep the CR in Deleting and requeue while the kyma-gateway DNSEntry is still being deleted", func() {
			// given: a Gardener cluster, a CR being deleted with the Kyma Gateway finalizer, and a DNSEntry
			// that Gardener's finalizer keeps around after the delete request
			now := metav1.NewTime(time.Now())
			apiGatewayCR := &operatorv1alpha1.APIGateway{
				ObjectMeta: metav1.ObjectMeta{
					Name:              apiGatewayCRName,
					Namespace:         testNamespace,
					DeletionTimestamp: &now,
					Finalizers:        []string{ApiGatewayFinalizer, gateway.KymaGatewayFinalizer},
				},
				Spec: operatorv1alpha1.APIGatewaySpec{EnableKymaGateway: new(true)},
			}
			shootInfo := &corev1.ConfigMap{
				ObjectMeta: metav1.ObjectMeta{Name: "shoot-info", Namespace: "kube-system"},
				Data:       map[string]string{"domain": "some.gardener.domain"},
			}
			dnsEntry := &dnsv1alpha1.DNSEntry{
				ObjectMeta: metav1.ObjectMeta{
					Name:       "kyma-gateway",
					Namespace:  "kyma-system",
					Finalizers: []string{"garden.dns.gardener.cloud/compound"},
				},
			}

			c := createFakeClient(apiGatewayCR, shootInfo, dnsEntry)
			agr := &APIGatewayReconciler{
				Client:               c,
				Scheme:               getTestScheme(),
				log:                  logr.Discard(),
				oathkeeperReconciler: oathkeeperReconcilerWithoutVerification{},
			}

			// when
			result, err := agr.Reconcile(context.Background(), reconcile.Request{NamespacedName: types.NamespacedName{Namespace: testNamespace, Name: apiGatewayCRName}})

			// then: a plain requeue on the DNSEntry deletion interval, not an error-driven backoff
			Expect(err).ShouldNot(HaveOccurred())
			Expect(result).Should(Equal(reconcile.Result{RequeueAfter: dnsEntryDeletionRequeueInterval}))

			stored := &operatorv1alpha1.APIGateway{}
			Expect(c.Get(context.Background(), client.ObjectKeyFromObject(apiGatewayCR), stored)).To(Succeed())
			Expect(stored.GetFinalizers()).To(ContainElement(gateway.KymaGatewayFinalizer))
			Expect(stored.Status.State).To(Equal(operatorv1alpha1.Deleting))
			Expect(stored.Status.Description).To(ContainSubstring("kyma-gateway DNSEntry"))

			readyCond := apimeta.FindStatusCondition(stored.Status.Conditions, operatorv1alpha1.ConditionTypeReady)
			Expect(readyCond).ToNot(BeNil())
			Expect(readyCond.Status).To(Equal(metav1.ConditionFalse))
			Expect(readyCond.Reason).To(Equal(operatorv1alpha1.ReasonDeletionProgressing))

			progressingCond := apimeta.FindStatusCondition(stored.Status.Conditions, operatorv1alpha1.ConditionTypeDeletionProgressing)
			Expect(progressingCond).ToNot(BeNil())
			Expect(progressingCond.Status).To(Equal(metav1.ConditionTrue))
			Expect(progressingCond.Reason).To(Equal(operatorv1alpha1.ReasonDeletionProgressing))
		})

		It("Should not delete API-Gateway CR if there are any APIRules on cluster", func() {
			// given
			now := metav1.NewTime(time.Now())
			networkPoliciesEnabled := false
			apiGatewayCR := &operatorv1alpha1.APIGateway{ObjectMeta: metav1.ObjectMeta{
				Name:              apiGatewayCRName,
				Namespace:         testNamespace,
				DeletionTimestamp: &now,
				Finalizers:        []string{ApiGatewayFinalizer},
			},
				Spec: operatorv1alpha1.APIGatewaySpec{
					NetworkPoliciesEnabled: &networkPoliciesEnabled,
				},
			}

			var rules []client.Object
			// we initialize more than 5 objects, so we validate if we show only 5 in a condition
			for i := 0; i < 6; i++ {
				apiRule := &gatewayv1beta1.APIRule{
					TypeMeta: metav1.TypeMeta{Kind: "APIRule"},
					ObjectMeta: metav1.ObjectMeta{
						Name:      fmt.Sprintf("api-rule-%d", i),
						Namespace: "default",
					},
				}
				rules = append(rules, apiRule)
			}

			c := createFakeClient(append(rules, apiGatewayCR)...)
			agr := &APIGatewayReconciler{
				Client:               c,
				Scheme:               getTestScheme(),
				log:                  logr.Discard(),
				oathkeeperReconciler: oathkeeperReconcilerWithoutVerification{},
			}

			// when
			result, err := agr.Reconcile(context.Background(), reconcile.Request{NamespacedName: types.NamespacedName{Namespace: testNamespace, Name: apiGatewayCRName}})

			// then
			Expect(err).Should(HaveOccurred())
			Expect(err.Error()).To(Equal("could not delete API-Gateway CR since there are APIRule(s) that block its deletion"))
			Expect(result).Should(Equal(reconcile.Result{}))

			Expect(c.Get(context.Background(), client.ObjectKeyFromObject(apiGatewayCR), apiGatewayCR)).Should(Succeed())
			Expect(apiGatewayCR.Status.State).To(Equal(operatorv1alpha1.Warning))
			Expect(apiGatewayCR.Status.Description).To(Equal("There are APIRule(s) that block the deletion of API-Gateway CR. Please take a look at kyma-system/api-gateway-controller-manager logs to see more information about the warning"))
			Expect(apiGatewayCR.GetObjectMeta().GetFinalizers()).To(ContainElement(ApiGatewayFinalizer))

			Expect(apiGatewayCR.Status.Conditions).To(ContainElement(MatchFields(IgnoreExtras, Fields{
				"Type":    Equal(operatorv1alpha1.ConditionTypeReady),
				"Message": Equal("API Gateway deletion blocked because of the existing custom resources: default/api-rule-0, default/api-rule-1, default/api-rule-2, default/api-rule-3, default/api-rule-4"),
				"Status":  Equal(metav1.ConditionFalse),
			})))
			networkPolicyCond := apimeta.FindStatusCondition(apiGatewayCR.Status.Conditions, operatorv1alpha1.ConditionTypeNetworkPolicy)
			Expect(networkPolicyCond).To(BeNil())
		})

		It("Should not delete API-Gateway CR if there are any ORY Oathkeeper Rules on cluster", func() {
			// given
			now := metav1.NewTime(time.Now())
			apiGatewayCR := &operatorv1alpha1.APIGateway{
				ObjectMeta: metav1.ObjectMeta{
					Name:              apiGatewayCRName,
					Namespace:         testNamespace,
					DeletionTimestamp: &now,
					Finalizers:        []string{ApiGatewayFinalizer},
				},
			}
			var rules []client.Object
			for i := 0; i < 6; i++ {
				// we initialize more than 5 objects, so we validate if we show only 5 in a condition
				r := &oryv1alpha1.Rule{
					ObjectMeta: metav1.ObjectMeta{
						Name:      fmt.Sprintf("ory-rule-%d", i),
						Namespace: "default",
					},
				}

				rules = append(rules, r)
			}
			c := createFakeClient(append(rules, apiGatewayCR)...)
			agr := &APIGatewayReconciler{
				Client:               c,
				Scheme:               getTestScheme(),
				log:                  logr.Discard(),
				oathkeeperReconciler: oathkeeperReconcilerWithoutVerification{},
			}

			// when
			result, err := agr.Reconcile(context.Background(), reconcile.Request{NamespacedName: types.NamespacedName{Namespace: testNamespace, Name: apiGatewayCRName}})

			// then
			Expect(err).Should(HaveOccurred())
			Expect(err.Error()).To(Equal("could not delete API-Gateway CR since there are ORY Oathkeeper Rule(s) that block its deletion"))
			Expect(result).Should(Equal(reconcile.Result{}))

			Expect(c.Get(context.Background(), client.ObjectKeyFromObject(apiGatewayCR), apiGatewayCR)).Should(Succeed())
			Expect(apiGatewayCR.Status.State).To(Equal(operatorv1alpha1.Warning))
			Expect(apiGatewayCR.Status.Description).To(Equal("There are ORY Oathkeeper Rule(s) that block the deletion of API-Gateway CR. Please take a look at kyma-system/api-gateway-controller-manager logs to see more information about the warning"))
			Expect(apiGatewayCR.GetObjectMeta().GetFinalizers()).To(ContainElement(ApiGatewayFinalizer))

			Expect(apiGatewayCR.Status.Conditions).To(ContainElement(MatchFields(IgnoreExtras, Fields{
				"Type":    Equal(operatorv1alpha1.ConditionTypeReady),
				"Message": Equal("API Gateway deletion blocked because of the existing custom resources: default/ory-rule-0, default/ory-rule-1, default/ory-rule-2, default/ory-rule-3, default/ory-rule-4"),
				"Status":  Equal(metav1.ConditionFalse),
			})))
		})
		It("Should not set status to Processing when Ready condition ObservedGeneration is up to date", func() {
			// given
			readyCond := operatorv1alpha1.ReadyCondition()
			readyCond.ObservedGeneration = 3
			apiGatewayCR := &operatorv1alpha1.APIGateway{
				ObjectMeta: metav1.ObjectMeta{
					Name:       apiGatewayCRName,
					Namespace:  testNamespace,
					Finalizers: []string{ApiGatewayFinalizer},
					Generation: 3,
				},
				Status: operatorv1alpha1.APIGatewayStatus{
					State:      operatorv1alpha1.Ready,
					Conditions: []metav1.Condition{readyCond},
				},
			}

			c := createFakeClient(apiGatewayCR)
			sc := &statusCapturingClient{Client: c}
			agr := &APIGatewayReconciler{
				Client:               sc,
				Scheme:               getTestScheme(),
				log:                  logr.Discard(),
				oathkeeperReconciler: oathkeeperReconcilerWithoutVerification{},
			}

			// when
			_, err := agr.Reconcile(context.Background(), reconcile.Request{NamespacedName: types.NamespacedName{Namespace: testNamespace, Name: apiGatewayCRName}})

			// then
			Expect(err).ShouldNot(HaveOccurred())
			Expect(sc.capturedStates).ShouldNot(ContainElement(operatorv1alpha1.Processing))
		})

		It("Should set status to Processing when CR has no Ready condition (initial install)", func() {
			// given
			apiGatewayCR := &operatorv1alpha1.APIGateway{
				ObjectMeta: metav1.ObjectMeta{
					Name:       apiGatewayCRName,
					Namespace:  testNamespace,
					Finalizers: []string{ApiGatewayFinalizer},
					Generation: 1,
				},
			}

			c := createFakeClient(apiGatewayCR)
			sc := &statusCapturingClient{Client: c}
			agr := &APIGatewayReconciler{
				Client:               sc,
				Scheme:               getTestScheme(),
				log:                  logr.Discard(),
				oathkeeperReconciler: oathkeeperReconcilerWithoutVerification{},
			}

			// when
			_, err := agr.Reconcile(context.Background(), reconcile.Request{NamespacedName: types.NamespacedName{Namespace: testNamespace, Name: apiGatewayCRName}})

			// then
			Expect(err).ShouldNot(HaveOccurred())
			Expect(sc.capturedStates).Should(ContainElement(operatorv1alpha1.Processing))
		})

		It("Should set status to Processing when CR generation advanced since last Ready condition (spec changed)", func() {
			// given
			readyCond := operatorv1alpha1.ReadyCondition()
			apiGatewayCR := &operatorv1alpha1.APIGateway{
				ObjectMeta: metav1.ObjectMeta{
					Name:       apiGatewayCRName,
					Namespace:  testNamespace,
					Finalizers: []string{ApiGatewayFinalizer},
					Generation: 4,
				},
				Status: operatorv1alpha1.APIGatewayStatus{
					State:      operatorv1alpha1.Ready,
					Conditions: []metav1.Condition{readyCond},
				},
			}

			c := createFakeClient(apiGatewayCR)
			sc := &statusCapturingClient{Client: c}
			agr := &APIGatewayReconciler{
				Client:               sc,
				Scheme:               getTestScheme(),
				log:                  logr.Discard(),
				oathkeeperReconciler: oathkeeperReconcilerWithoutVerification{},
			}

			// when
			_, err := agr.Reconcile(context.Background(), reconcile.Request{NamespacedName: types.NamespacedName{Namespace: testNamespace, Name: apiGatewayCRName}})

			// then
			Expect(err).ShouldNot(HaveOccurred())
			Expect(sc.capturedStates).Should(ContainElement(operatorv1alpha1.Processing))
		})

		It("Should preserve stale conditions when dependencies are missing for the current generation", func() {
			// given
			apiGatewayCR := &operatorv1alpha1.APIGateway{
				ObjectMeta: metav1.ObjectMeta{
					Name:       apiGatewayCRName,
					Namespace:  testNamespace,
					Finalizers: []string{ApiGatewayFinalizer},
					Generation: 3,
				},
				Status: operatorv1alpha1.APIGatewayStatus{
					State: operatorv1alpha1.Ready,
					Conditions: []metav1.Condition{
						{Type: operatorv1alpha1.ConditionTypeReady, Status: metav1.ConditionTrue, Reason: operatorv1alpha1.ReasonReconcileSucceeded, ObservedGeneration: 2},
						{Type: operatorv1alpha1.ConditionTypeKymaGateway, Status: metav1.ConditionTrue, Reason: operatorv1alpha1.ReasonKymaGatewayReconcileSucceeded, ObservedGeneration: 2},
						{Type: operatorv1alpha1.ConditionTypeDNSEntry, Status: metav1.ConditionTrue, Reason: operatorv1alpha1.ReasonDNSEntryReconcileSucceeded, ObservedGeneration: 2},
						{Type: operatorv1alpha1.ConditionTypeCertificate, Status: metav1.ConditionTrue, Reason: operatorv1alpha1.ReasonCertificateReconcileSucceeded, ObservedGeneration: 2},
					},
				},
			}

			c := createFakeClientWithoutVirtualServiceCRD(apiGatewayCR)
			sc := &statusCapturingClient{Client: c}
			agr := &APIGatewayReconciler{
				Client:               sc,
				Scheme:               getTestScheme(),
				log:                  logr.Discard(),
				oathkeeperReconciler: oathkeeperReconcilerWithoutVerification{},
			}

			// when
			result, err := agr.Reconcile(context.Background(), reconcile.Request{NamespacedName: types.NamespacedName{Namespace: testNamespace, Name: apiGatewayCRName}})

			// then
			Expect(err).To(HaveOccurred())
			Expect(result).To(Equal(reconcile.Result{}))
			Expect(sc.capturedStates).To(ContainElement(operatorv1alpha1.Processing))

			Expect(c.Get(context.Background(), client.ObjectKeyFromObject(apiGatewayCR), apiGatewayCR)).Should(Succeed())
			Expect(apiGatewayCR.Status.State).To(Equal(operatorv1alpha1.Error))
			Expect(apiGatewayCR.Status.Description).To(ContainSubstring("virtualservices.networking.istio.io"))

			readyCond := apimeta.FindStatusCondition(apiGatewayCR.Status.Conditions, operatorv1alpha1.ConditionTypeReady)
			Expect(readyCond).ToNot(BeNil())
			Expect(readyCond.Status).To(Equal(metav1.ConditionFalse))
			Expect(readyCond.Reason).To(Equal(operatorv1alpha1.ReasonReconcileFailed))
			Expect(readyCond.ObservedGeneration).To(Equal(int64(3)))

			depCond := apimeta.FindStatusCondition(apiGatewayCR.Status.Conditions, operatorv1alpha1.ConditionTypeDependencies)
			Expect(depCond).ToNot(BeNil())
			Expect(depCond.Status).To(Equal(metav1.ConditionFalse))
			Expect(depCond.Reason).To(Equal(operatorv1alpha1.ReasonDependenciesMissing))
			Expect(depCond.ObservedGeneration).To(Equal(int64(3)))

			networkCond := apimeta.FindStatusCondition(apiGatewayCR.Status.Conditions, operatorv1alpha1.ConditionTypeNetworkPolicy)
			Expect(networkCond).To(BeNil())

			gatewayCond := apimeta.FindStatusCondition(apiGatewayCR.Status.Conditions, operatorv1alpha1.ConditionTypeKymaGateway)
			Expect(gatewayCond).ToNot(BeNil())
			Expect(gatewayCond.Status).To(Equal(metav1.ConditionTrue))
			Expect(gatewayCond.Reason).To(Equal(operatorv1alpha1.ReasonKymaGatewayReconcileSucceeded))
			Expect(gatewayCond.ObservedGeneration).To(Equal(int64(2)))

			dnsCond := apimeta.FindStatusCondition(apiGatewayCR.Status.Conditions, operatorv1alpha1.ConditionTypeDNSEntry)
			Expect(dnsCond).ToNot(BeNil())
			Expect(dnsCond.Status).To(Equal(metav1.ConditionTrue))
			Expect(dnsCond.Reason).To(Equal(operatorv1alpha1.ReasonDNSEntryReconcileSucceeded))
			Expect(dnsCond.ObservedGeneration).To(Equal(int64(2)))

			certCond := apimeta.FindStatusCondition(apiGatewayCR.Status.Conditions, operatorv1alpha1.ConditionTypeCertificate)
			Expect(certCond).ToNot(BeNil())
			Expect(certCond.Status).To(Equal(metav1.ConditionTrue))
			Expect(certCond.Reason).To(Equal(operatorv1alpha1.ReasonCertificateReconcileSucceeded))
			Expect(certCond.ObservedGeneration).To(Equal(int64(2)))
		})

		It("Should refresh stale conditions after dependencies recover", func() {
			// given
			apiGatewayCR := &operatorv1alpha1.APIGateway{
				ObjectMeta: metav1.ObjectMeta{
					Name:       apiGatewayCRName,
					Namespace:  testNamespace,
					Finalizers: []string{ApiGatewayFinalizer},
					Generation: 3,
				},
				Status: operatorv1alpha1.APIGatewayStatus{
					State: operatorv1alpha1.Ready,
					Conditions: []metav1.Condition{
						{Type: operatorv1alpha1.ConditionTypeReady, Status: metav1.ConditionTrue, Reason: operatorv1alpha1.ReasonReconcileSucceeded, ObservedGeneration: 2},
						{Type: operatorv1alpha1.ConditionTypeKymaGateway, Status: metav1.ConditionTrue, Reason: operatorv1alpha1.ReasonKymaGatewayReconcileSucceeded, ObservedGeneration: 2},
					},
				},
			}

			c := createFakeClientWithoutVirtualServiceCRD(apiGatewayCR)
			agr := &APIGatewayReconciler{
				Client:               c,
				Scheme:               getTestScheme(),
				log:                  logr.Discard(),
				oathkeeperReconciler: oathkeeperReconcilerWithoutVerification{},
			}

			By("failing the first reconcile because VirtualService CRD is missing")
			_, err := agr.Reconcile(context.Background(), reconcile.Request{NamespacedName: types.NamespacedName{Namespace: testNamespace, Name: apiGatewayCRName}})
			Expect(err).To(HaveOccurred())

			By("restoring the missing dependency and reconciling again")
			Expect(c.Create(context.Background(), &apiextensionsv1.CustomResourceDefinition{ObjectMeta: metav1.ObjectMeta{Name: "virtualservices.networking.istio.io"}})).To(Succeed())
			result, err := agr.Reconcile(context.Background(), reconcile.Request{NamespacedName: types.NamespacedName{Namespace: testNamespace, Name: apiGatewayCRName}})

			// then
			Expect(err).ShouldNot(HaveOccurred())
			Expect(result).Should(Equal(reconcile.Result{RequeueAfter: defaultApiGatewayReconciliationInterval}))

			Expect(c.Get(context.Background(), client.ObjectKeyFromObject(apiGatewayCR), apiGatewayCR)).Should(Succeed())
			Expect(apiGatewayCR.Status.State).To(Equal(operatorv1alpha1.Ready))

			readyCond := apimeta.FindStatusCondition(apiGatewayCR.Status.Conditions, operatorv1alpha1.ConditionTypeReady)
			Expect(readyCond).ToNot(BeNil())
			Expect(readyCond.Status).To(Equal(metav1.ConditionTrue))
			Expect(readyCond.Reason).To(Equal(operatorv1alpha1.ReasonReconcileSucceeded))
			Expect(readyCond.ObservedGeneration).To(Equal(int64(3)))

			depCond := apimeta.FindStatusCondition(apiGatewayCR.Status.Conditions, operatorv1alpha1.ConditionTypeDependencies)
			Expect(depCond).ToNot(BeNil())
			Expect(depCond.Status).To(Equal(metav1.ConditionTrue))
			Expect(depCond.Reason).To(Equal(operatorv1alpha1.ReasonDependenciesReconcileSucceeded))
			Expect(depCond.ObservedGeneration).To(Equal(int64(3)))

			networkCond := apimeta.FindStatusCondition(apiGatewayCR.Status.Conditions, operatorv1alpha1.ConditionTypeNetworkPolicy)
			Expect(networkCond).To(BeNil())

			gatewayCond := apimeta.FindStatusCondition(apiGatewayCR.Status.Conditions, operatorv1alpha1.ConditionTypeKymaGateway)
			Expect(gatewayCond).To(BeNil())
		})
	})
})

func createFakeClientWithoutVirtualServiceCRD(objects ...client.Object) client.Client {
	crds := []apiextensionsv1.CustomResourceDefinition{
		{ObjectMeta: metav1.ObjectMeta{Name: "gateways.networking.istio.io"}},
		{ObjectMeta: metav1.ObjectMeta{Name: "dnsentries.dns.gardener.cloud"}},
		{ObjectMeta: metav1.ObjectMeta{Name: "certificates.cert.gardener.cloud"}},
	}

	fakeClient := fake.NewClientBuilder().WithScheme(getTestScheme()).WithObjects(objects...).WithStatusSubresource(objects...).Build()

	for _, crd := range crds {
		Expect(fakeClient.Create(context.Background(), &crd)).To(Succeed())
	}

	return fakeClient
}

type shouldFailClient struct {
	client.Client
	FailOnList bool
}

func (p *shouldFailClient) List(ctx context.Context, list client.ObjectList, _ ...client.ListOption) error {
	if p.FailOnList {
		return goerrors.New("fail on purpose")
	}
	return p.Client.List(ctx, list)
}

type statusCapturingClient struct {
	client.Client
	capturedStates []operatorv1alpha1.State
}

func (s *statusCapturingClient) Status() client.SubResourceWriter {
	return &statusCapturingStatusWriter{SubResourceWriter: s.Client.Status(), owner: s}
}

type statusCapturingStatusWriter struct {
	client.SubResourceWriter
	owner *statusCapturingClient
}

func (sc *statusCapturingStatusWriter) Update(ctx context.Context, obj client.Object, opts ...client.SubResourceUpdateOption) error {
	if ag, ok := obj.(*operatorv1alpha1.APIGateway); ok {
		sc.owner.capturedStates = append(sc.owner.capturedStates, ag.Status.State)
	}
	return sc.SubResourceWriter.Update(ctx, obj, opts...)
}
