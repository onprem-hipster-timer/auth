package consent_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// sessionWith는 identity의 whoami 본문이다. aal은 세션의 AAL이고, methods는 인증 방법과 마친 지 지난 시간의 쌍이다.
func sessionWith(identity, aal string, methods ...any) string {
	out := `{"identity":{"id":"` + identity + `"},"authenticator_assurance_level":"` + aal + `","authentication_methods":[`
	for i := 0; i+1 < len(methods); i += 2 {
		if i > 0 {
			out += ","
		}
		at := time.Now().Add(-methods[i+1].(time.Duration)).UTC().Format(time.RFC3339Nano)
		out += `{"method":"` + methods[i].(string) + `","completed_at":"` + at + `"}`
	}
	return out + `]}`
}

// freshSession은 identity가 비밀번호 뒤 방금 method로 2단계 인증을 마친 AAL2 세션의 whoami 본문이다.
func freshSession(identity, method string) string {
	return sessionWith(identity, "aal2", "password", time.Minute, method, time.Second)
}

// metadataStart는 session(whoami 본문)의 브라우저로 https client_id 클라이언트의 인가 요청을 처음 받은 응답과 수락·거부다.
func metadataStart(t *testing.T, session string) (result, []put) {
	t.Helper()
	m := metadataRequest{scope: []string{"mcp:read"}, query: redirectTo("https://app.example.com/cb")}
	f := &fakeOry{requests: map[string]string{"c1": m.json()}, sessions: map[string]string{"ory_kratos_session=me": session}}
	resp := request(t, "GET", newTestService(t, f, "https://app.example.com/consent")+"/consent?consent_challenge=c1",
		http.Header{"Cookie": {"ory_kratos_session=me"}}, "")
	return resp, f.taken()
}

// metadataDecide는 session(whoami 본문)의 브라우저로 https client_id 클라이언트의 인가 요청을 수락한 응답과 수락·거부다.
func metadataDecide(t *testing.T, session string) (result, []put) {
	t.Helper()
	m := metadataRequest{scope: []string{"mcp:read"}, query: redirectTo("https://app.example.com/cb")}
	f := &fakeOry{requests: map[string]string{"c1": m.json()}, sessions: map[string]string{"ory_kratos_session=me": session}}
	resp := requestPost(t, newTestService(t, f, ""), `{"consent_challenge":"c1","accept":true,"write":true}`)
	return resp, f.taken()
}

// refusedSessions는 https client_id 클라이언트의 인가를 받지 못하는 세션이다.
var refusedSessions = map[string]string{
	"2단계 인증 없는 AAL1 세션":       sessionWith("identity-1", "aal1", "password", time.Second),
	"11분 전에 2단계 인증을 마친 세션":    sessionWith("identity-1", "aal2", "password", time.Hour, "totp", 11*time.Minute),
	"11분 전에 복구 코드를 쓴 세션":      sessionWith("identity-1", "aal2", "password", time.Hour, "lookup_secret", 11*time.Minute),
	"AAL1인데 방금 TOTP를 적은 세션":   sessionWith("identity-1", "aal1", "totp", time.Second),
	"AAL2인데 2단계 인증 방법이 없는 세션": sessionWith("identity-1", "aal2", "password", time.Second, "code", time.Second),
	"마친 시각이 없는 TOTP의 AAL2 세션": `{"identity":{"id":"identity-1"},"authenticator_assurance_level":"aal2","authentication_methods":[{"method":"totp"}]}`,
}

func TestStartMetadataClientSecondFactor(t *testing.T) {
	for name, session := range refusedSessions {
		t.Run(name+"의 브라우저로 온 https client_id 클라이언트의 인가 요청은 인가 화면 없이 access_denied로 거부한다", func(t *testing.T) {
			resp, puts := metadataStart(t, session)
			require.Equal(t, 303, resp.status, "응답 %+v", resp)
			assertRejected(t, puts)
		})
	}
	t.Run("다른 사용자가 방금 2단계 인증을 마친 세션의 브라우저로 온 요청은 access_denied로 거부한다", func(t *testing.T) {
		resp, puts := metadataStart(t, freshSession("identity-2", "totp"))
		require.Equal(t, 303, resp.status, "응답 %+v", resp)
		assertRejected(t, puts)
	})
	t.Run("세션 쿠키 없이 온 요청은 access_denied로 거부한다", func(t *testing.T) {
		m := metadataRequest{scope: []string{"mcp:read"}, query: redirectTo("https://app.example.com/cb")}
		f := &fakeOry{requests: map[string]string{"c1": m.json()}}
		resp := request(t, "GET", newTestService(t, f, "https://app.example.com/consent")+"/consent?consent_challenge=c1", nil, "")
		require.Equal(t, 303, resp.status, "응답 %+v", resp)
		assertRejected(t, f.taken())
	})
	for _, method := range []string{"totp", "lookup_secret"} {
		t.Run("방금 "+method+"로 2단계 인증을 마친 subject의 세션이면 인가 화면으로 보낸다", func(t *testing.T) {
			resp, puts := metadataStart(t, freshSession("identity-1", method))
			require.Equal(t, 303, resp.status, "응답 %+v", resp)
			require.Equal(t, "https://app.example.com/consent?consent_challenge=c1", resp.location)
			require.Empty(t, puts)
		})
	}
	t.Run("9분 전에 2단계 인증을 마친 세션이면 인가 화면으로 보낸다", func(t *testing.T) {
		resp, puts := metadataStart(t, sessionWith("identity-1", "aal2", "password", time.Hour, "totp", 9*time.Minute))
		require.Equal(t, "https://app.example.com/consent?consent_challenge=c1", resp.location)
		require.Empty(t, puts)
	})
}

func TestDecideMetadataClientSecondFactor(t *testing.T) {
	for name, session := range refusedSessions {
		t.Run(name+"으로 https client_id 클라이언트의 인가를 수락하면 access_denied로 거부한다", func(t *testing.T) {
			resp, puts := metadataDecide(t, session)
			require.Equal(t, 200, resp.status, "응답 %+v", resp)
			assertRejected(t, puts)
		})
	}
	t.Run("다른 사용자의 세션으로 수락하면 수락·거부하지 않고 403 consent_forbidden으로 응답한다", func(t *testing.T) {
		resp, puts := metadataDecide(t, freshSession("identity-2", "totp"))
		require.Equal(t, 403, resp.status, "응답 %+v", resp)
		require.Equal(t, forbiddenJSON, resp.body)
		require.Empty(t, puts)
	})
	for _, method := range []string{"totp", "lookup_secret"} {
		t.Run("방금 "+method+"로 2단계 인증을 마친 subject의 세션으로 수락하면 수락한다", func(t *testing.T) {
			resp, puts := metadataDecide(t, freshSession("identity-1", method))
			require.Equal(t, 200, resp.status, "응답 %+v", resp)
			require.Len(t, puts, 1)
			require.Equal(t, "accept", puts[0].action)
		})
	}
}

func TestOtherClientSecondFactor(t *testing.T) {
	t.Run("https client_id 클라이언트가 아니면 2단계 인증 없는 AAL1 세션으로 수락해도 수락한다", func(t *testing.T) {
		f := &fakeOry{requests: map[string]string{"c1": consentRequestJSON(false, false)},
			sessions: map[string]string{"ory_kratos_session=me": sessionWith("identity-1", "aal1", "password", time.Hour)}}
		resp := requestPost(t, newTestService(t, f, ""), `{"consent_challenge":"c1","accept":true}`)
		require.Equal(t, 200, resp.status, "응답 %+v", resp)
		assertAccepted(t, f.taken())
	})
	t.Run("https client_id 클라이언트가 아니면 세션 없이 온 skip 요청도 수락한다", func(t *testing.T) {
		f := &fakeOry{requests: map[string]string{"c1": consentRequestJSON(true, false)}}
		resp := request(t, "GET", newTestService(t, f, "")+"/consent?consent_challenge=c1", nil, "")
		require.Equal(t, 303, resp.status, "응답 %+v", resp)
		assertAccepted(t, f.taken())
	})
}
