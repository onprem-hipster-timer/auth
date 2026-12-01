package consent_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/apierror"
	"github.com/onprem-hipster-timer/auth/internal/consent"
	"github.com/onprem-hipster-timer/auth/internal/ory/hydraapi"
)

// failingRequests는 승인 요청을 읽거나 수락·거부하면 err를 반환하는 Hydra 자리다.
type failingRequests struct {
	err error
}

func (f failingRequests) ConsentRequest(context.Context, string) (*hydraapi.OAuth2ConsentRequest, error) {
	return nil, f.err
}

func (f failingRequests) AcceptConsentRequest(context.Context, string, any) (string, error) {
	return "", f.err
}

func (f failingRequests) RejectConsentRequest(context.Context, string, any) (string, error) {
	return "", f.err
}

func TestWriteError(t *testing.T) {
	gone := apierror.InvalidConsentChallenge(http.StatusGone).Response()
	cases := []struct {
		name string
		err  error
		want apierror.Response
	}{
		{"감싼 apierror.Error는 그 상태와 본문으로 응답한다", fmt.Errorf("승인 요청: %w", apierror.InvalidConsentChallenge(http.StatusGone)), gone},
		{"다른 오류와 함께 있는 apierror.Error는 그 상태와 본문으로 응답한다",
			errors.Join(errors.New("x"), apierror.ConsentForbidden), apierror.ConsentForbidden.Response()},
		{"apierror.Error를 담지 않은 오류는 Unavailable로 응답한다", errors.New("x"), apierror.Unavailable.Response()},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			server := httptest.NewServer((&consent.Service{Requests: failingRequests{c.err}}).Handler())
			t.Cleanup(server.Close)
			resp := request(t, "GET", server.URL+"/consent?consent_challenge=c1", nil, "")
			require.Equal(t, c.want.Status, resp.status, "응답 %+v", resp)
			require.Equal(t, c.want.Body, resp.body)
		})
	}
}

func TestHydraDecisionErrors(t *testing.T) {
	cases := []struct {
		name   string
		status int
		want   apierror.Response
	}{
		{"Hydra가 수락에 409로 답하면 409 invalid_consent_challenge로 응답한다", http.StatusConflict,
			apierror.InvalidConsentChallenge(http.StatusConflict).Response()},
		{"Hydra가 수락에 500으로 답하면 502로 응답한다", http.StatusInternalServerError, apierror.Unavailable.Response()},
		{"Hydra가 수락에 redirect_to 없이 답하면 502로 응답한다", http.StatusOK, apierror.Unavailable.Response()},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ory := &fakeOry{requests: map[string]string{"c1": consentRequestJSON(true, false)}}
			hydra := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPut {
					ory.ServeHTTP(w, r)
					return
				}
				w.WriteHeader(c.status)
				_, _ = io.WriteString(w, `{}`)
			})
			resp := request(t, "GET", newTestService(t, hydra, "")+"/consent?consent_challenge=c1", nil, "")
			require.Equal(t, c.want.Status, resp.status, "응답 %+v", resp)
			require.Equal(t, c.want.Body, resp.body)
		})
	}
}
