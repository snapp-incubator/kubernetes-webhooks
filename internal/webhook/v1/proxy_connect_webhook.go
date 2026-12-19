package v1

import (
	"context"
	"fmt"

	admissionv1 "k8s.io/api/admission/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/webhook/admission"
)

const proxyConnectWebhookPath = "/validate-proxy-connect"

var (
	proxyConnectLog = logf.Log.WithName("proxy-connect-webhook")

	deniedProxyConnectUsers = map[string]struct{}{
		// CVE-2026-126533
		"system:serviceaccount:kube-system:generic-garbage-collector": {},
		"system:kube-controller-manager":                              {},
		// CVE-2026-141373
		"system:serviceaccount:openshift-operator-lifecycle-manager:olm-operator-serviceaccount": {},
	}
)

// SetupProxyConnectWebhookWithManager registers the proxy CONNECT validating webhook in the manager.
func SetupProxyConnectWebhookWithManager(mgr ctrl.Manager) {
	mgr.GetWebhookServer().Register(proxyConnectWebhookPath, &admission.Webhook{
		Handler: &ProxyConnectValidator{},
	})
}

// +kubebuilder:webhook:path=/validate-proxy-connect,mutating=false,failurePolicy=fail,sideEffects=None,groups="",resources=pods/proxy;services/proxy;nodes/proxy,verbs=connect,versions=v1,name=vproxyconnect-v1.spcld.io,admissionReviewVersions=v1

// ProxyConnectValidator blocks selected system controllers from using Pod, Service, and Node proxy subresources.
type ProxyConnectValidator struct{}

var _ admission.Handler = &ProxyConnectValidator{}

// Handle validates proxy CONNECT admission requests against the denied username list.
func (v *ProxyConnectValidator) Handle(_ context.Context, req admission.Request) admission.Response {
	if req.Operation != admissionv1.Connect {
		return admission.Allowed("")
	}

	if err := validateProxyConnectUser(req.UserInfo.Username); err != nil {
		proxyConnectLog.Info("denied proxy CONNECT request",
			"username", req.UserInfo.Username,
			"resource", req.Resource.Resource,
			"subResource", req.SubResource,
			"namespace", req.Namespace,
			"name", req.Name,
		)
		return admission.Denied(err.Error())
	}

	return admission.Allowed("")
}

func validateProxyConnectUser(username string) error {
	if _, denied := deniedProxyConnectUsers[username]; denied {
		return fmt.Errorf(
			"user %q is not allowed to use proxy subresources (CVE-2026-126533, CVE-2026-141373)",
			username,
		)
	}

	return nil
}
