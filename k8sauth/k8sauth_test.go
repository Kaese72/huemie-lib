package k8sauth

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	authenticationv1 "k8s.io/api/authentication/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"
)

func TestRequireServiceAccount(t *testing.T) {
	const audience = "test-audience"
	user := func(name string) authenticationv1.TokenReviewStatus {
		return authenticationv1.TokenReviewStatus{Authenticated: true, User: authenticationv1.UserInfo{Username: name}}
	}
	for name, tc := range map[string]struct {
		header    string
		allowed   []string
		status    authenticationv1.TokenReviewStatus
		reviewErr error
		want      int
	}{
		"allowed":             {header: "Bearer t", allowed: []string{"caller"}, status: user("system:serviceaccount:ns:caller"), want: http.StatusOK},
		"other account":       {header: "Bearer t", allowed: []string{"caller"}, status: user("system:serviceaccount:ns:default"), want: http.StatusUnauthorized},
		"other namespace":     {header: "Bearer t", allowed: []string{"caller"}, status: user("system:serviceaccount:other:caller"), want: http.StatusUnauthorized},
		"empty allow-list":    {header: "Bearer t", allowed: nil, status: user("system:serviceaccount:ns:caller"), want: http.StatusUnauthorized},
		"not authenticated":   {header: "Bearer t", allowed: []string{"caller"}, want: http.StatusUnauthorized},
		"token review failed": {header: "Bearer t", allowed: []string{"caller"}, reviewErr: errors.New("apiserver down"), want: http.StatusUnauthorized},
		"no token":            {header: "", allowed: []string{"caller"}, status: user("system:serviceaccount:ns:caller"), want: http.StatusUnauthorized},
		"not a bearer token":  {header: "t", allowed: []string{"caller"}, status: user("system:serviceaccount:ns:caller"), want: http.StatusUnauthorized},
	} {
		t.Run(name, func(t *testing.T) {
			clientset := fake.NewSimpleClientset()
			clientset.PrependReactor("create", "tokenreviews", func(action k8stesting.Action) (bool, runtime.Object, error) {
				review := action.(k8stesting.CreateAction).GetObject().(*authenticationv1.TokenReview)
				if len(review.Spec.Audiences) != 1 || review.Spec.Audiences[0] != audience {
					t.Errorf("unexpected audiences %v", review.Spec.Audiences)
				}
				return true, &authenticationv1.TokenReview{Status: tc.status}, tc.reviewErr
			})
			handler := RequireServiceAccount(clientset, tc.allowed, audience, "ns")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			if tc.header != "" {
				req.Header.Set("Authorization", tc.header)
			}
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, req)
			if w.Code != tc.want {
				t.Fatalf("got %d, want %d", w.Code, tc.want)
			}
		})
	}
}
