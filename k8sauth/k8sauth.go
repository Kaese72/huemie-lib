// Package k8sauth provides an HTTP middleware that authenticates callers as
// Kubernetes ServiceAccounts, via the TokenReview API, for service-to-service
// calls where a human use token is not appropriate -- e.g. a trusted pod
// minting something privileged on another service's behalf. Any caller whose
// bearer token is not a valid, unexpired token for an allow-listed
// ServiceAccount name in this process's own namespace is rejected; a valid
// token for the right name in a different namespace, or any other service
// account, is rejected exactly the same as an invalid token.
package k8sauth

import (
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/Kaese72/huemie-lib/liberrors"
	"github.com/Kaese72/huemie-lib/logging"
	authenticationv1 "k8s.io/api/authentication/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
)

const namespaceFile = "/var/run/secrets/kubernetes.io/serviceaccount/namespace"

// NewInClusterClientset builds a Kubernetes clientset from this pod's own
// in-cluster credentials, for use with RequireServiceAccount.
//
// apiserverProxyURL, if non-empty, routes this clientset's traffic through
// that HTTP CONNECT proxy (e.g. "http://kube-apiserver-proxy:6443") instead
// of the apiserver's ClusterIP directly -- some deployments need this because
// NetworkPolicy can't reliably restrict egress straight to the ClusterIP
// (kube-proxy's DNAT to the real backend happens before NetworkPolicy is
// enforced). This is deliberately passed in rather than left for
// client-go/rest's default of consulting HTTPS_PROXY/the process
// environment: this process may make other outbound HTTPS calls (e.g. to a
// cloud service) that must never be routed through an apiserver-only proxy,
// and a blanket HTTPS_PROXY env var would silently do exactly that. With
// apiserverProxyURL empty, the environment is explicitly ignored too, so
// this clientset's behavior never depends on an env var set for an unrelated
// purpose.
func NewInClusterClientset(apiserverProxyURL string) (*kubernetes.Clientset, error) {
	cfg, err := rest.InClusterConfig()
	if err != nil {
		return nil, fmt.Errorf("load in-cluster config: %w", err)
	}
	if apiserverProxyURL != "" {
		proxyURL, err := url.Parse(apiserverProxyURL)
		if err != nil {
			return nil, fmt.Errorf("parse apiserver proxy URL: %w", err)
		}
		cfg.Proxy = http.ProxyURL(proxyURL)
	} else {
		cfg.Proxy = func(*http.Request) (*url.URL, error) { return nil, nil }
	}
	return kubernetes.NewForConfig(cfg)
}

// CurrentNamespace returns this pod's own namespace, as kubelet writes it
// into every pod's filesystem -- the namespace RequireServiceAccount checks
// allowed callers against.
func CurrentNamespace() (string, error) {
	data, err := os.ReadFile(namespaceFile)
	if err != nil {
		return "", fmt.Errorf("read current namespace: %w", err)
	}
	return strings.TrimSpace(string(data)), nil
}

// RequireServiceAccount returns middleware that accepts a request only if its
// bearer token is a valid Kubernetes ServiceAccount token, issued for
// audience, naming one of allowedNames' own ServiceAccounts in namespace --
// never a caller-supplied namespace, so a compromised/misconfigured caller
// can't claim to be in a different namespace. Every other request --
// missing/malformed/expired token, right name wrong namespace, or any
// unlisted ServiceAccount -- gets the same 401, so a caller can't
// distinguish "wrong identity" from "wrong namespace" from "bad token". The
// reason is logged instead, in particular when the TokenReview call itself
// failed (apiserver or its proxy unreachable, or missing RBAC), which says
// nothing about the caller.
//
// namespace is the caller's responsibility to resolve, not this function's:
// in production it should be this process's own namespace (CurrentNamespace),
// but a service may need to accept a configured override for local
// development, where there is no real pod filesystem to read it from -- see
// each service's own `debug.*` config for that escape hatch. This function
// stays agnostic to where namespace came from.
func RequireServiceAccount(clientset kubernetes.Interface, allowedNames []string, audience string, namespace string) func(http.Handler) http.Handler {
	allowed := make(map[string]bool, len(allowedNames))
	for _, name := range allowedNames {
		allowed["system:serviceaccount:"+namespace+":"+name] = true
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			authHeader := r.Header.Get("Authorization")
			token := strings.TrimPrefix(authHeader, "Bearer ")
			if token == "" || token == authHeader {
				liberrors.NewApiError(liberrors.Unauthorized, fmt.Errorf("missing bearer token")).WriteHTTP(w)
				return
			}
			review, err := clientset.AuthenticationV1().TokenReviews().Create(r.Context(), &authenticationv1.TokenReview{
				Spec: authenticationv1.TokenReviewSpec{Token: token, Audiences: []string{audience}},
			}, metav1.CreateOptions{})
			if err != nil {
				logging.Error("could not verify a service account token: TokenReview failed: " + err.Error())
				liberrors.NewApiError(liberrors.Unauthorized, fmt.Errorf("not an authorized service account")).WriteHTTP(w)
				return
			}
			if !review.Status.Authenticated || review.Status.Error != "" || !allowed[review.Status.User.Username] {
				logging.Warn("refused a service account token", map[string]interface{}{
					"authenticated": review.Status.Authenticated,
					"username":      review.Status.User.Username,
					"reviewError":   review.Status.Error,
				})
				liberrors.NewApiError(liberrors.Unauthorized, fmt.Errorf("not an authorized service account")).WriteHTTP(w)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
