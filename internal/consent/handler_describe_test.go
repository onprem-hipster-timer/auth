package consent_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDescribe(t *testing.T) {
	f := &fakeOry{
		requests: map[string]string{"c1": consentRequestJSON(false, false)},
		sessions: map[string]string{"ory_kratos_session=me": "identity-1", "ory_kratos_session=other": "identity-2"},
	}
	address := newTestService(t, f, "") + "/consent/request?consent_challenge=c1"
	t.Run("subject의 세션에는 클라이언트 id와 이름, 요청한 scope와 audience만 반환한다", func(t *testing.T) {
		resp := request(t, "GET", address, http.Header{"Cookie": {"ory_kratos_session=me"}}, "")
		want := `{"client_id":"client-1","client_name":"앱","requested_access_token_audience":["app-api"],"requested_scope":["openid","offline_access"]}`
		require.Equal(t, 200, resp.status, "응답 %+v", resp)
		require.Equal(t, want, resp.body)
	})
	t.Run("다른 identity의 세션에는 403 consent_forbidden으로 응답한다", func(t *testing.T) {
		resp := request(t, "GET", address, http.Header{"Cookie": {"ory_kratos_session=other"}}, "")
		require.Equal(t, 403, resp.status, "응답 %+v", resp)
		require.Equal(t, forbiddenJSON, resp.body)
	})
}
