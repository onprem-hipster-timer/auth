package consent_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDecide(t *testing.T) {
	newFake := func() *fakeOry {
		return &fakeOry{
			requests: map[string]string{"c1": consentRequestJSON(false, false)},
			sessions: map[string]string{"ory_kratos_session=me": "identity-1", "ory_kratos_session=other": "identity-2", "st-me": "identity-1"},
		}
	}
	t.Run("subject의 쿠키 세션으로 수락하면 클레임과 함께 수락하고 200 redirect_to로 응답한다", func(t *testing.T) {
		f := newFake()
		resp := request(t, "POST", newTestService(t, f, "")+"/consent", jsonHeader("Cookie", "ory_kratos_session=me"), `{"consent_challenge":"c1","accept":true}`)
		require.Equal(t, 200, resp.status, "응답 %+v", resp)
		require.Equal(t, `{"redirect_to":"https://auth.example.com/oauth2/auth?accept=1"}`, resp.body)
		assertAccepted(t, f.taken())
	})
	t.Run("subject의 세션 토큰으로 거부하면 access_denied로 거부하고 200 redirect_to로 응답한다", func(t *testing.T) {
		f := newFake()
		resp := request(t, "POST", newTestService(t, f, "")+"/consent", jsonHeader("X-Session-Token", "st-me"), `{"consent_challenge":"c1","accept":false}`)
		puts := f.taken()
		require.Equal(t, 200, resp.status, "응답 %+v", resp)
		require.Len(t, puts, 1, "수락·거부")
		require.Equal(t, "reject", puts[0].action)
		require.Equal(t, "access_denied", puts[0].body["error"])
	})
	for _, c := range []struct{ name, header, value string }{
		{"다른 identity의 세션", "Cookie", "ory_kratos_session=other"},
		{"끝난 세션", "Cookie", "ory_kratos_session=gone"},
		{"세션 없는 요청", "", ""},
	} {
		t.Run(c.name+"으로 보낸 수락은 수락·거부하지 않고 403 consent_forbidden으로 응답한다", func(t *testing.T) {
			f := newFake()
			resp := request(t, "POST", newTestService(t, f, "")+"/consent", jsonHeader(c.header, c.value), `{"consent_challenge":"c1","accept":true}`)
			require.Equal(t, 403, resp.status, "응답 %+v", resp)
			require.Equal(t, forbiddenJSON, resp.body)
			require.Empty(t, f.taken())
		})
	}
	for _, c := range []struct{ name, contentType, body string }{
		{"accept가 없는 본문", "application/json", `{"consent_challenge":"c1"}`},
		{"consent_challenge가 없는 본문", "application/json", `{"accept":true}`},
		{"JSON이 아닌 본문", "application/json", `consent_challenge=c1`},
		{"Content-Type이 JSON이 아닌 요청", "text/plain", `{"consent_challenge":"c1","accept":true}`},
	} {
		t.Run(c.name+"은 400 invalid_request_body로 응답한다", func(t *testing.T) {
			f := newFake()
			header := http.Header{"Content-Type": {c.contentType}, "Cookie": {"ory_kratos_session=me"}}
			resp := request(t, "POST", newTestService(t, f, "")+"/consent", header, c.body)
			require.Equal(t, 400, resp.status, "응답 %+v", resp)
			require.Equal(t, invalidBodyJSON, resp.body)
			require.Empty(t, f.taken())
		})
	}
}

// assertRejected는 puts가 access_denied로 거부한 것 하나뿐인지(수락하지 않았는지) 검사한다.
func assertRejected(t *testing.T, puts []put) {
	t.Helper()
	require.Len(t, puts, 1, "수락·거부")
	require.Equal(t, "reject", puts[0].action)
	require.Equal(t, "access_denied", puts[0].body["error"])
}

func TestAcceptAccount(t *testing.T) {
	inactive := strings.Replace(identityJSON, `"state":"active"`, `"state":"inactive"`, 1)
	noState := strings.Replace(identityJSON, `"state":"active",`, ``, 1)
	accounts := []struct {
		name     string
		identity string
		idStatus int
	}{
		{"state가 inactive인 identity", inactive, 0},
		{"state가 없는 identity", noState, 0},
		{"Kratos에 없는(404) identity", "", http.StatusNotFound},
	}
	for _, c := range accounts {
		t.Run(c.name+"의 skip_consent 인가 요청은 수락하지 않고 access_denied로 거부한 뒤 redirect_to로 303 응답한다", func(t *testing.T) {
			f := &fakeOry{requests: map[string]string{"c1": consentRequestJSON(false, true)}, identity: c.identity, idStatus: c.idStatus}
			resp := request(t, "GET", newTestService(t, f, "")+"/consent?consent_challenge=c1", nil, "")
			require.Equal(t, 303, resp.status, "응답 %+v", resp)
			require.Equal(t, "https://auth.example.com/oauth2/auth?reject=1", resp.location)
			assertRejected(t, f.taken())
		})
		t.Run(c.name+"의 세션으로 보낸 수락은 수락하지 않고 access_denied로 거부한 뒤 200 redirect_to로 응답한다", func(t *testing.T) {
			f := &fakeOry{
				requests: map[string]string{"c1": consentRequestJSON(false, false)},
				sessions: map[string]string{"ory_kratos_session=me": "identity-1"},
				identity: c.identity, idStatus: c.idStatus,
			}
			resp := request(t, "POST", newTestService(t, f, "")+"/consent", jsonHeader("Cookie", "ory_kratos_session=me"), `{"consent_challenge":"c1","accept":true}`)
			require.Equal(t, 200, resp.status, "응답 %+v", resp)
			require.Equal(t, `{"redirect_to":"https://auth.example.com/oauth2/auth?reject=1"}`, resp.body)
			assertRejected(t, f.taken())
		})
	}
	for _, status := range []int{401, 500, 503} {
		t.Run("Kratos가 identity 조회에 "+http.StatusText(status)+"로 답하면 수락·거부하지 않고 502로 응답한다", func(t *testing.T) {
			f := &fakeOry{requests: map[string]string{"c1": consentRequestJSON(false, true)}, idStatus: status}
			resp := request(t, "GET", newTestService(t, f, "")+"/consent?consent_challenge=c1", nil, "")
			require.Equal(t, 502, resp.status, "응답 %+v", resp)
			require.Equal(t, unavailableJSON, resp.body)
			require.Empty(t, f.taken())
		})
	}
}
