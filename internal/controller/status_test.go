package controller

import (
	"context"
	"fmt"

	operatorv1alpha1 "github.com/kyma-project/api-gateway/apis/operator/v1alpha1"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

var _ = Describe("status", func() {

	Context("UpdateApiGatewayStatus", func() {

		It("Should Update APIGateway CR state and set description", func() {
			// given
			cr := operatorv1alpha1.APIGateway{
				ObjectMeta: metav1.ObjectMeta{Name: "test"},
			}

			k8sClient := createFakeClient(&cr)
			// when
			err := UpdateApiGatewayStatus(context.Background(), k8sClient, &cr, ErrorStatus(fmt.Errorf("test error"), "test description"), false)

			// then
			Expect(err).ToNot(HaveOccurred())
			Expect(k8sClient.Get(context.Background(), types.NamespacedName{Name: "test"}, &cr)).To(Succeed())
			Expect(cr.Status.State).To(Equal(operatorv1alpha1.Error))
			Expect(cr.Status.Description).To(Equal("test description"))
		})

		It("Should return error if update status fails", func() {
			// given
			cr := operatorv1alpha1.APIGateway{
				ObjectMeta: metav1.ObjectMeta{Name: "test"},
			}

			k8sClient := fake.NewClientBuilder().Build()
			// when
			err := UpdateApiGatewayStatus(context.Background(), k8sClient, &cr, ReadyStatus(operatorv1alpha1.ReadyCondition()), false)

			// then
			Expect(err).To(HaveOccurred())
		})

		It("Should contain condition that is not nil and with expected value", func() {
			// given
			condition := metav1.Condition{Type: operatorv1alpha1.ConditionTypeReady, Status: metav1.ConditionFalse, Reason: "test"}

			cr := operatorv1alpha1.APIGateway{
				ObjectMeta: metav1.ObjectMeta{Name: "test"},
			}
			k8sClient := createFakeClient(&cr)

			// when
			err := UpdateApiGatewayStatus(context.Background(), k8sClient, &cr, ErrorStatus(fmt.Errorf(""), "", condition), false)

			// then
			Expect(err).To(BeNil())
			Expect(k8sClient.Get(context.Background(), types.NamespacedName{Name: "test"}, &cr)).To(Succeed())
			readyCond := meta.FindStatusCondition(cr.Status.Conditions, operatorv1alpha1.ConditionTypeReady)
			Expect(readyCond).ToNot(BeNil())
			Expect(readyCond.Status).To(Equal(metav1.ConditionFalse))
		})

		It("Should preserve ObservedGeneration while Processing when condition type already exists", func() {
			// given
			cr := operatorv1alpha1.APIGateway{
				ObjectMeta: metav1.ObjectMeta{Name: "test", Generation: 5},
				Status: operatorv1alpha1.APIGatewayStatus{
					Conditions: []metav1.Condition{{Type: operatorv1alpha1.ConditionTypeReady, Status: metav1.ConditionTrue, ObservedGeneration: 3}},
				},
			}
			k8sClient := createFakeClient(&cr)

			// when
			err := UpdateApiGatewayStatus(context.Background(), k8sClient, &cr, ProcessingStatus(operatorv1alpha1.ProcessingCondition()), false)

			// then
			Expect(err).ToNot(HaveOccurred())
			Expect(k8sClient.Get(context.Background(), types.NamespacedName{Name: "test"}, &cr)).To(Succeed())
			readyCond := meta.FindStatusCondition(cr.Status.Conditions, operatorv1alpha1.ConditionTypeReady)
			Expect(readyCond).ToNot(BeNil())
			Expect(cr.Status.State).To(Equal(operatorv1alpha1.Processing))
			Expect(readyCond.Status).To(Equal(operatorv1alpha1.ProcessingCondition().Status))
			Expect(readyCond.Reason).To(Equal(operatorv1alpha1.ProcessingCondition().Reason))
			Expect(readyCond.ObservedGeneration).To(Equal(int64(3)))
		})

		It("Should leave ObservedGeneration as 0 on Processing when previous condition type does not exist", func() {
			// given
			cr := operatorv1alpha1.APIGateway{
				ObjectMeta: metav1.ObjectMeta{Name: "test", Generation: 5},
				Status: operatorv1alpha1.APIGatewayStatus{
					Conditions: []metav1.Condition{{Type: "Other", Status: metav1.ConditionTrue, ObservedGeneration: 9}},
				},
			}
			k8sClient := createFakeClient(&cr)

			// when
			err := UpdateApiGatewayStatus(context.Background(), k8sClient, &cr, ProcessingStatus(operatorv1alpha1.ProcessingCondition()), false)

			// then
			Expect(err).ToNot(HaveOccurred())
			Expect(k8sClient.Get(context.Background(), types.NamespacedName{Name: "test"}, &cr)).To(Succeed())
			readyCond := meta.FindStatusCondition(cr.Status.Conditions, operatorv1alpha1.ConditionTypeReady)
			Expect(readyCond).ToNot(BeNil())
			Expect(cr.Status.State).To(Equal(operatorv1alpha1.Processing))
			Expect(readyCond.Status).To(Equal(operatorv1alpha1.ProcessingCondition().Status))
			Expect(readyCond.Reason).To(Equal(operatorv1alpha1.ProcessingCondition().Reason))
			Expect(readyCond.ObservedGeneration).To(Equal(int64(0)))
		})

		It("Should set ObservedGeneration to current generation for non-Processing status", func() {
			// given
			cr := operatorv1alpha1.APIGateway{
				ObjectMeta: metav1.ObjectMeta{Name: "test", Generation: 8},
				Status: operatorv1alpha1.APIGatewayStatus{
					Conditions: []metav1.Condition{{Type: operatorv1alpha1.ConditionTypeReady, Status: metav1.ConditionUnknown, ObservedGeneration: 2}},
				},
			}
			k8sClient := createFakeClient(&cr)

			// when
			err := UpdateApiGatewayStatus(context.Background(), k8sClient, &cr, ReadyStatus(operatorv1alpha1.ReadyCondition()), false)

			// then
			Expect(err).ToNot(HaveOccurred())
			Expect(k8sClient.Get(context.Background(), types.NamespacedName{Name: "test"}, &cr)).To(Succeed())
			readyCond := meta.FindStatusCondition(cr.Status.Conditions, operatorv1alpha1.ConditionTypeReady)
			Expect(readyCond).ToNot(BeNil())
			Expect(cr.Status.State).To(Equal(operatorv1alpha1.Ready))
			Expect(readyCond.Status).To(Equal(metav1.ConditionTrue))
			Expect(readyCond.Reason).To(Equal(operatorv1alpha1.ReadyCondition().Reason))
			Expect(readyCond.ObservedGeneration).To(Equal(int64(8)))
		})

		It("Should set Ready condition status and reason for Warning state", func() {
			// given
			cr := operatorv1alpha1.APIGateway{ObjectMeta: metav1.ObjectMeta{Name: "test", Generation: 4}}
			k8sClient := createFakeClient(&cr)

			// when
			err := UpdateApiGatewayStatus(context.Background(), k8sClient, &cr,
				WarningStatus(fmt.Errorf("older CR exists"), "older CR exists", operatorv1alpha1.ErrorCondition(operatorv1alpha1.ReasonOlderCRExists, "older CR exists")), false)

			// then
			Expect(err).ToNot(HaveOccurred())
			Expect(k8sClient.Get(context.Background(), types.NamespacedName{Name: "test"}, &cr)).To(Succeed())
			readyCond := meta.FindStatusCondition(cr.Status.Conditions, operatorv1alpha1.ConditionTypeReady)
			Expect(readyCond).ToNot(BeNil())
			Expect(cr.Status.State).To(Equal(operatorv1alpha1.Warning))
			Expect(readyCond.Status).To(Equal(metav1.ConditionFalse))
			Expect(readyCond.Reason).To(Equal(operatorv1alpha1.ReasonOlderCRExists))
		})

		It("Should set Ready condition status and reason for Error state", func() {
			// given
			cr := operatorv1alpha1.APIGateway{ObjectMeta: metav1.ObjectMeta{Name: "test", Generation: 4}}
			k8sClient := createFakeClient(&cr)

			// when
			err := UpdateApiGatewayStatus(context.Background(), k8sClient, &cr,
				ErrorStatus(fmt.Errorf("boom"), "boom", operatorv1alpha1.ErrorCondition(operatorv1alpha1.ReasonReconcileFailed, "boom")), false)

			// then
			Expect(err).ToNot(HaveOccurred())
			Expect(k8sClient.Get(context.Background(), types.NamespacedName{Name: "test"}, &cr)).To(Succeed())
			readyCond := meta.FindStatusCondition(cr.Status.Conditions, operatorv1alpha1.ConditionTypeReady)
			Expect(readyCond).ToNot(BeNil())
			Expect(cr.Status.State).To(Equal(operatorv1alpha1.Error))
			Expect(readyCond.Status).To(Equal(metav1.ConditionFalse))
			Expect(readyCond.Reason).To(Equal(operatorv1alpha1.ReasonReconcileFailed))
		})

		It("Should set state, description and Ready condition for Deleting state", func() {
			// given
			cr := operatorv1alpha1.APIGateway{ObjectMeta: metav1.ObjectMeta{Name: "test", Generation: 4}}
			k8sClient := createFakeClient(&cr)

			// when
			err := UpdateApiGatewayStatus(context.Background(), k8sClient, &cr,
				DeletingStatus("waiting for DNSEntry", operatorv1alpha1.DeletionProgressingReadyCondition("waiting for DNSEntry"), operatorv1alpha1.DeletionProgressingCondition("waiting for DNSEntry")), false)

			// then
			Expect(err).ToNot(HaveOccurred())
			Expect(k8sClient.Get(context.Background(), types.NamespacedName{Name: "test"}, &cr)).To(Succeed())
			Expect(cr.Status.State).To(Equal(operatorv1alpha1.Deleting))
			Expect(cr.Status.Description).To(Equal("waiting for DNSEntry"))
			readyCond := meta.FindStatusCondition(cr.Status.Conditions, operatorv1alpha1.ConditionTypeReady)
			Expect(readyCond).ToNot(BeNil())
			Expect(readyCond.Status).To(Equal(metav1.ConditionFalse))
			Expect(readyCond.Reason).To(Equal(operatorv1alpha1.ReasonDeletionProgressing))
			Expect(readyCond.ObservedGeneration).To(Equal(int64(4)))

			progressingCond := meta.FindStatusCondition(cr.Status.Conditions, operatorv1alpha1.ConditionTypeDeletionProgressing)
			Expect(progressingCond).ToNot(BeNil())
			Expect(progressingCond.Status).To(Equal(metav1.ConditionTrue))
		})

		It("Should keep DeletionProgressing when a Warning write follows the Deleting write", func() {
			// given: the CR waits for the DNSEntry, then deletion becomes blocked (e.g. a new APIRule appears)
			cr := operatorv1alpha1.APIGateway{ObjectMeta: metav1.ObjectMeta{Name: "test", Generation: 4}}
			k8sClient := createFakeClient(&cr)
			Expect(UpdateApiGatewayStatus(context.Background(), k8sClient, &cr,
				DeletingStatus("waiting for DNSEntry", operatorv1alpha1.DeletionProgressingReadyCondition("waiting for DNSEntry"), operatorv1alpha1.DeletionProgressingCondition("waiting for DNSEntry")), false)).To(Succeed())

			// when
			msg := "Kyma Gateway deletion blocked because of the existing custom resources: api-rule"
			err := UpdateApiGatewayStatus(context.Background(), k8sClient, &cr,
				WarningStatus(fmt.Errorf("blocked"), "blocked", operatorv1alpha1.DeletionBlockedExistingResourcesCondition(msg)), false)

			// then: Ready and the state follow the latest write, one Ready condition remains
			Expect(err).ToNot(HaveOccurred())
			Expect(k8sClient.Get(context.Background(), types.NamespacedName{Name: "test"}, &cr)).To(Succeed())
			Expect(cr.Status.State).To(Equal(operatorv1alpha1.Warning))
			readyCond := meta.FindStatusCondition(cr.Status.Conditions, operatorv1alpha1.ConditionTypeReady)
			Expect(readyCond).ToNot(BeNil())
			Expect(readyCond.Reason).To(Equal(operatorv1alpha1.ReasonDeletionBlockedExistingResources))

			// DeletionProgressing is not pruned by a non-terminal write; it goes away with the CR.
			progressingCond := meta.FindStatusCondition(cr.Status.Conditions, operatorv1alpha1.ConditionTypeDeletionProgressing)
			Expect(progressingCond).ToNot(BeNil())
			Expect(progressingCond.Status).To(Equal(metav1.ConditionTrue))
		})

		It("Should replace an existing Ready condition instead of duplicating it", func() {
			// given
			cr := operatorv1alpha1.APIGateway{
				ObjectMeta: metav1.ObjectMeta{Name: "test", Generation: 9},
				Status: operatorv1alpha1.APIGatewayStatus{
					Conditions: []metav1.Condition{
						{Type: operatorv1alpha1.ConditionTypeReady, Status: metav1.ConditionUnknown, Reason: "OldReason", ObservedGeneration: 1},
						{Type: "Other", Status: metav1.ConditionTrue},
					},
				},
			}
			k8sClient := createFakeClient(&cr)

			// when
			err := UpdateApiGatewayStatus(context.Background(), k8sClient, &cr, ReadyStatus(operatorv1alpha1.ReadyCondition()), false)

			// then
			Expect(err).ToNot(HaveOccurred())
			Expect(k8sClient.Get(context.Background(), types.NamespacedName{Name: "test"}, &cr)).To(Succeed())
			var readyConditions []metav1.Condition
			for _, condition := range cr.Status.Conditions {
				if condition.Type == operatorv1alpha1.ConditionTypeReady {
					readyConditions = append(readyConditions, condition)
				}
			}
			Expect(readyConditions).To(HaveLen(1))
			Expect(readyConditions[0].Reason).To(Equal(operatorv1alpha1.ReadyCondition().Reason))
			Expect(readyConditions[0].Status).To(Equal(metav1.ConditionTrue))
		})

		It("Should preserve unrelated conditions and write passed conditions", func() {
			// given
			cr := operatorv1alpha1.APIGateway{
				ObjectMeta: metav1.ObjectMeta{Name: "test", Generation: 7},
				Status: operatorv1alpha1.APIGatewayStatus{
					Conditions: []metav1.Condition{
						{Type: operatorv1alpha1.ConditionTypeNetworkPolicy, Status: metav1.ConditionTrue, Reason: operatorv1alpha1.ReasonNetworkPolicyReconcileSucceeded, ObservedGeneration: 3},
						{Type: operatorv1alpha1.ConditionTypeReady, Status: metav1.ConditionTrue, Reason: operatorv1alpha1.ReasonReconcileSucceeded, ObservedGeneration: 3},
					},
				},
			}
			k8sClient := createFakeClient(&cr)

			// when
			msg := "Kyma Gateway deletion blocked because of the existing custom resources: blocking-api-rule"
			err := UpdateApiGatewayStatus(context.Background(), k8sClient, &cr,
				WarningStatus(fmt.Errorf("blocked"), "blocked",
					operatorv1alpha1.DeletionBlockedExistingResourcesCondition(msg),
					operatorv1alpha1.KymaGatewayDeletionBlockedCondition(msg)), false)

			// then
			Expect(err).ToNot(HaveOccurred())
			Expect(k8sClient.Get(context.Background(), types.NamespacedName{Name: "test"}, &cr)).To(Succeed())

			readyCond := meta.FindStatusCondition(cr.Status.Conditions, operatorv1alpha1.ConditionTypeReady)
			Expect(readyCond).ToNot(BeNil())
			Expect(readyCond.Status).To(Equal(metav1.ConditionFalse))
			Expect(readyCond.Reason).To(Equal(operatorv1alpha1.ReasonDeletionBlockedExistingResources))

			gatewayCond := meta.FindStatusCondition(cr.Status.Conditions, operatorv1alpha1.ConditionTypeKymaGateway)
			Expect(gatewayCond).ToNot(BeNil())
			Expect(gatewayCond.Status).To(Equal(metav1.ConditionFalse))
			Expect(gatewayCond.Reason).To(Equal(operatorv1alpha1.ReasonKymaGatewayDeletionBlocked))
			Expect(gatewayCond.Message).To(Equal(msg))
			Expect(gatewayCond.ObservedGeneration).To(Equal(int64(7)))

			networkCond := meta.FindStatusCondition(cr.Status.Conditions, operatorv1alpha1.ConditionTypeNetworkPolicy)
			Expect(networkCond).ToNot(BeNil())
			Expect(networkCond.Status).To(Equal(metav1.ConditionTrue))
			Expect(networkCond.ObservedGeneration).To(Equal(int64(3)))
		})

		It("Should preserve condition ObservedGeneration while Processing when the condition already exists", func() {
			// given
			cr := operatorv1alpha1.APIGateway{
				ObjectMeta: metav1.ObjectMeta{Name: "test", Generation: 5},
				Status: operatorv1alpha1.APIGatewayStatus{
					Conditions: []metav1.Condition{
						{Type: operatorv1alpha1.ConditionTypeReady, Status: metav1.ConditionTrue, ObservedGeneration: 3},
						{Type: operatorv1alpha1.ConditionTypeNetworkPolicy, Status: metav1.ConditionTrue, Reason: operatorv1alpha1.ReasonNetworkPolicyReconcileSucceeded, ObservedGeneration: 3},
					},
				},
			}
			k8sClient := createFakeClient(&cr)

			// when
			err := UpdateApiGatewayStatus(context.Background(), k8sClient, &cr,
				ProcessingStatus(
					operatorv1alpha1.ProcessingCondition(),
					operatorv1alpha1.NetworkPolicyReadyCondition(),
				), false)

			// then
			Expect(err).ToNot(HaveOccurred())
			Expect(k8sClient.Get(context.Background(), types.NamespacedName{Name: "test"}, &cr)).To(Succeed())

			readyCond := meta.FindStatusCondition(cr.Status.Conditions, operatorv1alpha1.ConditionTypeReady)
			Expect(readyCond).ToNot(BeNil())
			Expect(readyCond.Status).To(Equal(operatorv1alpha1.ProcessingCondition().Status))
			Expect(readyCond.ObservedGeneration).To(Equal(int64(3)))

			networkCond := meta.FindStatusCondition(cr.Status.Conditions, operatorv1alpha1.ConditionTypeNetworkPolicy)
			Expect(networkCond).ToNot(BeNil())
			Expect(networkCond.Status).To(Equal(metav1.ConditionTrue))
			Expect(networkCond.Reason).To(Equal(operatorv1alpha1.ReasonNetworkPolicyReconcileSucceeded))
			Expect(networkCond.ObservedGeneration).To(Equal(int64(3)))
		})

		It("Should refresh conditions to current generation when reconciliation recovers", func() {
			// given
			cr := operatorv1alpha1.APIGateway{
				ObjectMeta: metav1.ObjectMeta{Name: "test", Generation: 6},
				Status: operatorv1alpha1.APIGatewayStatus{
					Conditions: []metav1.Condition{
						{Type: operatorv1alpha1.ConditionTypeReady, Status: metav1.ConditionFalse, Reason: operatorv1alpha1.ReasonReconcileFailed, ObservedGeneration: 5},
						{Type: operatorv1alpha1.ConditionTypeDependencies, Status: metav1.ConditionFalse, Reason: operatorv1alpha1.ReasonDependenciesMissing, ObservedGeneration: 5},
						{Type: operatorv1alpha1.ConditionTypeKymaGateway, Status: metav1.ConditionTrue, Reason: operatorv1alpha1.ReasonKymaGatewayReconcileSucceeded, ObservedGeneration: 5},
						{Type: operatorv1alpha1.ConditionTypeNetworkPolicy, Status: metav1.ConditionTrue, Reason: operatorv1alpha1.ReasonNetworkPolicyReconcileSucceeded, ObservedGeneration: 5},
					},
				},
			}
			k8sClient := createFakeClient(&cr)

			// when
			err := UpdateApiGatewayStatus(context.Background(), k8sClient, &cr,
				ReadyStatus(
					operatorv1alpha1.DependenciesReadyCondition(),
					operatorv1alpha1.KymaGatewayReadyCondition(),
					operatorv1alpha1.NetworkPolicyReadyCondition(),
					operatorv1alpha1.ReadyCondition(),
				), false)

			// then
			Expect(err).ToNot(HaveOccurred())
			Expect(k8sClient.Get(context.Background(), types.NamespacedName{Name: "test"}, &cr)).To(Succeed())

			Expect(cr.Status.State).To(Equal(operatorv1alpha1.Ready))

			readyCond := meta.FindStatusCondition(cr.Status.Conditions, operatorv1alpha1.ConditionTypeReady)
			Expect(readyCond).ToNot(BeNil())
			Expect(readyCond.Status).To(Equal(metav1.ConditionTrue))
			Expect(readyCond.ObservedGeneration).To(Equal(int64(6)))

			depCond := meta.FindStatusCondition(cr.Status.Conditions, operatorv1alpha1.ConditionTypeDependencies)
			Expect(depCond).ToNot(BeNil())
			Expect(depCond.Status).To(Equal(metav1.ConditionTrue))
			Expect(depCond.Reason).To(Equal(operatorv1alpha1.ReasonDependenciesReconcileSucceeded))
			Expect(depCond.ObservedGeneration).To(Equal(int64(6)))

			gatewayCond := meta.FindStatusCondition(cr.Status.Conditions, operatorv1alpha1.ConditionTypeKymaGateway)
			Expect(gatewayCond).ToNot(BeNil())
			Expect(gatewayCond.Status).To(Equal(metav1.ConditionTrue))
			Expect(gatewayCond.Reason).To(Equal(operatorv1alpha1.ReasonKymaGatewayReconcileSucceeded))
			Expect(gatewayCond.ObservedGeneration).To(Equal(int64(6)))

			networkCond := meta.FindStatusCondition(cr.Status.Conditions, operatorv1alpha1.ConditionTypeNetworkPolicy)
			Expect(networkCond).ToNot(BeNil())
			Expect(networkCond.Status).To(Equal(metav1.ConditionTrue))
			Expect(networkCond.Reason).To(Equal(operatorv1alpha1.ReasonNetworkPolicyReconcileSucceeded))
			Expect(networkCond.ObservedGeneration).To(Equal(int64(6)))
		})
	})

	Context("ToAPIGatewayStatus", func() {

		It("Should return Error with description set", func() {
			// given
			status := ErrorStatus(fmt.Errorf("test error"), "test description")

			// when
			apiGatewayStatus, err := status.ToAPIGatewayStatus()

			// then
			Expect(err).ToNot(HaveOccurred())
			Expect(apiGatewayStatus.State).To(Equal(operatorv1alpha1.Error))
			Expect(apiGatewayStatus.Description).To(Equal("test description"))
		})

		It("Should return Warning with description set", func() {
			// given
			status := WarningStatus(fmt.Errorf("test error"), "test description")

			// when
			apiGatewayStatus, err := status.ToAPIGatewayStatus()

			// then
			Expect(err).ToNot(HaveOccurred())
			Expect(apiGatewayStatus.State).To(Equal(operatorv1alpha1.Warning))
			Expect(apiGatewayStatus.Description).To(Equal("test description"))
		})

		It("Should return Deleting with description set", func() {
			// given
			status := DeletingStatus("test description")

			// when
			apiGatewayStatus, err := status.ToAPIGatewayStatus()

			// then
			Expect(err).ToNot(HaveOccurred())
			Expect(apiGatewayStatus.State).To(Equal(operatorv1alpha1.Deleting))
			Expect(apiGatewayStatus.Description).To(Equal("test description"))
			Expect(status.IsDeleting()).To(BeTrue())
			Expect(status.IsReady()).To(BeFalse())
			// Deleting carries no error: the controller requeues it explicitly instead of via the error.
			Expect(status.NestedError()).ToNot(HaveOccurred())
		})

		It("Should return Ready with default description", func() {
			// given
			status := ReadyStatus(metav1.Condition{})

			// when
			apiGatewayStatus, err := status.ToAPIGatewayStatus()

			// then
			Expect(err).ToNot(HaveOccurred())
			Expect(apiGatewayStatus.State).To(Equal(operatorv1alpha1.Ready))
			Expect(apiGatewayStatus.Description).To(Equal("Successfully reconciled"))
		})

	})

	Context("SetConditions", func() {
		It("Should not overwrite conditions already owned by the status", func() {
			// given
			s := WarningStatus(
				fmt.Errorf("older CR exists"),
				"older CR exists",
				operatorv1alpha1.ErrorCondition(operatorv1alpha1.ReasonOlderCRExists, "older CR exists"),
			)

			// when — attempt to overwrite Ready with a ReadyCondition from accumulated list
			s.SetConditions(operatorv1alpha1.ReadyCondition(), operatorv1alpha1.NetworkPolicyReadyCondition())

			// then — own ErrorCondition for Ready wins, NetworkPolicy is added as it was absent
			apiGatewayStatus, err := s.ToAPIGatewayStatus()
			Expect(err).ToNot(HaveOccurred())

			readyCond := meta.FindStatusCondition(apiGatewayStatus.Conditions, operatorv1alpha1.ConditionTypeReady)
			Expect(readyCond).ToNot(BeNil())
			Expect(readyCond.Status).To(Equal(metav1.ConditionFalse))
			Expect(readyCond.Reason).To(Equal(operatorv1alpha1.ReasonOlderCRExists))

			networkCond := meta.FindStatusCondition(apiGatewayStatus.Conditions, operatorv1alpha1.ConditionTypeNetworkPolicy)
			Expect(networkCond).ToNot(BeNil())
			Expect(networkCond.Status).To(Equal(metav1.ConditionTrue))
			Expect(networkCond.Reason).To(Equal(operatorv1alpha1.ReasonNetworkPolicyReconcileSucceeded))
		})
	})

	Context("IsError", func() {
		It("Should return true if status is Error", func() {
			// given
			status := ErrorStatus(fmt.Errorf("test error"), "test description")

			// when
			isError := status.IsError()

			// then
			Expect(isError).To(BeTrue())
		})
		It("Should return false if status is not Error", func() {
			// given
			status := WarningStatus(fmt.Errorf("test error"), "test description")

			// when
			isError := status.IsError()

			// then
			Expect(isError).To(BeFalse())
		})
	})

	Context("IsWarning", func() {
		It("Should return true if status is Warning", func() {
			// given
			status := WarningStatus(fmt.Errorf("test error"), "test description")

			// when
			isWarning := status.IsWarning()

			// then
			Expect(isWarning).To(BeTrue())
		})
		It("Should return false if status is not Warning", func() {
			// given
			status := ErrorStatus(fmt.Errorf("test error"), "test description")

			// when
			isWarning := status.IsWarning()

			// then
			Expect(isWarning).To(BeFalse())
		})
	})

	Context("IsReady", func() {
		It("Should return true if status is Ready", func() {
			// given
			status := ReadyStatus(metav1.Condition{})

			// when
			result := status.IsReady()

			// then
			Expect(result).To(BeTrue())
		})
		It("Should return false if status is not Ready", func() {
			// given
			status := ErrorStatus(fmt.Errorf("test error"), "test description")

			// when
			result := status.IsReady()

			// then
			Expect(result).To(BeFalse())
		})
	})
})
