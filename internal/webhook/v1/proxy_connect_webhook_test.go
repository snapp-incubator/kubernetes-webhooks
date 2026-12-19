package v1

import (
	"net/http"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	admissionv1 "k8s.io/api/admission/v1"
	authenticationv1 "k8s.io/api/authentication/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/webhook/admission"
)

var _ = Describe("Proxy CONNECT Webhook", func() {
	var validator ProxyConnectValidator

	DescribeTable("Should deny blocked users on proxy CONNECT requests",
		func(username, resource, namespace, name string) {
			req := admission.Request{
				AdmissionRequest: admissionv1.AdmissionRequest{
					Operation:   admissionv1.Connect,
					Resource:    metav1.GroupVersionResource{Version: "v1", Resource: resource},
					SubResource: "proxy",
					Namespace:   namespace,
					Name:        name,
					UserInfo:    authenticationv1.UserInfo{Username: username},
				},
			}

			resp := validator.Handle(ctx, req)
			Expect(resp.Allowed).To(BeFalse())
			Expect(resp.Result).NotTo(BeNil())
			Expect(resp.Result.Code).To(Equal(int32(http.StatusForbidden)))
			Expect(resp.Result.Reason).To(Equal(metav1.StatusReasonForbidden))
			Expect(resp.Result.Message).To(ContainSubstring(username))
		},
		Entry("garbage collector on pod proxy",
			"system:serviceaccount:kube-system:generic-garbage-collector", "pods", "default", "victim-pod"),
		Entry("garbage collector on service proxy",
			"system:serviceaccount:kube-system:generic-garbage-collector", "services", "kube-system", "victim-svc"),
		Entry("garbage collector on node proxy",
			"system:serviceaccount:kube-system:generic-garbage-collector", "nodes", "", "worker-1"),
		Entry("kube-controller-manager on pod proxy",
			"system:kube-controller-manager", "pods", "default", "victim-pod"),
		Entry("kube-controller-manager on service proxy",
			"system:kube-controller-manager", "services", "default", "victim-svc"),
		Entry("kube-controller-manager on node proxy",
			"system:kube-controller-manager", "nodes", "", "worker-1"),
		Entry("olm operator on pod proxy",
			"system:serviceaccount:openshift-operator-lifecycle-manager:olm-operator-serviceaccount",
			"pods", "default", "victim-pod"),
		Entry("olm operator on service proxy",
			"system:serviceaccount:openshift-operator-lifecycle-manager:olm-operator-serviceaccount",
			"services", "openshift-operator-lifecycle-manager", "victim-svc"),
		Entry("olm operator on node proxy",
			"system:serviceaccount:openshift-operator-lifecycle-manager:olm-operator-serviceaccount",
			"nodes", "", "worker-1"),
	)

	DescribeTable("Should allow non-blocked users on proxy CONNECT requests",
		func(username string) {
			req := admission.Request{
				AdmissionRequest: admissionv1.AdmissionRequest{
					Operation:   admissionv1.Connect,
					Resource:    metav1.GroupVersionResource{Version: "v1", Resource: "pods"},
					SubResource: "proxy",
					Namespace:   "default",
					Name:        "app-pod",
					UserInfo:    authenticationv1.UserInfo{Username: username},
				},
			}

			resp := validator.Handle(ctx, req)
			Expect(resp.Allowed).To(BeTrue())
		},
		Entry("regular user", "alice"),
		Entry("other system serviceaccount", "system:serviceaccount:kube-system:other-controller"),
		Entry("empty username", ""),
		Entry("prefix/suffix mismatch for kube-controller-manager", "system:kube-controller-manager-extra"),
		Entry("prefix/suffix mismatch for garbage collector",
			"system:serviceaccount:kube-system:generic-garbage-collector-2"),
		Entry("different namespace for olm serviceaccount",
			"system:serviceaccount:other-ns:olm-operator-serviceaccount"),
	)

	DescribeTable("Should allow non-CONNECT operations even for blocked users",
		func(op admissionv1.Operation) {
			req := admission.Request{
				AdmissionRequest: admissionv1.AdmissionRequest{
					Operation:   op,
					Resource:    metav1.GroupVersionResource{Version: "v1", Resource: "pods"},
					SubResource: "proxy",
					Namespace:   "default",
					Name:        "app-pod",
					UserInfo:    authenticationv1.UserInfo{Username: "system:kube-controller-manager"},
				},
			}

			resp := validator.Handle(ctx, req)
			Expect(resp.Allowed).To(BeTrue())
		},
		Entry("CREATE", admissionv1.Create),
		Entry("UPDATE", admissionv1.Update),
		Entry("DELETE", admissionv1.Delete),
	)
})
