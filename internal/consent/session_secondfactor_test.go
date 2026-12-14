package consent_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// sessionWith는 회원 identity의 whoami 본문이다. aal은 세션의 AAL이고, methods는 인증 방법과 마친 지 지난 시간의 쌍이다.
func sessionWith(identity, aal string, methods ...any) string {
	return schemaSessionWith("default", identity, aal, methods...)
}

// schemaSessionWith는 sessionWith와 같되 identity의 schema id가 schema다.
func schemaSessionWith(schema, identity, aal string, methods ...any) string {
	out := `{"identity":{"id":"` + identity + `","schema_id":"` + schema + `"},"authenticator_assurance_level":"` + aal +
		`","authentication_methods":[`
	for i := 0; i+1 < len(methods); i += 2 {
		if i > 0 {
			out += ","
		}
		at := time.Now().Add(-methods[i+1].(time.Duration)).UTC().Format(time.RFC3339Nano)
		out += `{"method":"` + methods[i].(string) + `","completed_at":"` + at + `"}`
	}
	return out + `]}`
}

// secondFactorSession은 identity가 비밀번호 뒤 method로 2단계 인증을 마친 AAL2 세션의 whoami 본문이다.
func secondFactorSession(identity, method string) string {
	return sessionWith(identity, "aal2", "password", time.Minute, method, time.Second)
}

// metadataCall은 session(whoami 본문)의 브라우저로 https client_id 클라이언트의 인가 요청 c1에 method path(body)를 보낸 응답과
// 수락·거부다. 인가 화면 주소는 https://app.example.com/consent다.
func metadataCall(t *testing.T, session, method, path, body string) (result, []put) {
	t.Helper()
	m := metadataRequest{scope: []string{"mcp:read"}, query: redirectTo("https://app.example.com/cb")}
	f := &fakeOry{requests: map[string]string{"c1": m.json()}, sessions: map[string]string{"ory_kratos_session=me": session}}
	header := http.Header{"Cookie": {"ory_kratos_session=me"}}
	if body != "" {
		header.Set("Content-Type", "application/json")
	}
	resp := request(t, method, newTestService(t, f, "https://app.example.com/consent")+path, header, body)
	return resp, f.taken()
}

// metadataStart는 metadataCall로 인가 요청을 처음 받은 응답과 수락·거부다.
func metadataStart(t *testing.T, session string) (result, []put) {
	t.Helper()
	return metadataCall(t, session, "GET", "/consent?consent_challenge=c1", "")
}

// metadataDecide는 metadataCall로 인가 요청을 수락한 응답과 수락·거부다.
func metadataDecide(t *testing.T, session string) (result, []put) {
	t.Helper()
	return metadataCall(t, session, "POST", "/consent", `{"consent_challenge":"c1","accept":true,"write":true}`)
}

// metadataDescribe는 metadataCall로 인가 요청 값을 읽은 응답과 수락·거부다.
func metadataDescribe(t *testing.T, session string) (result, []put) {
	t.Helper()
	return metadataCall(t, session, "GET", "/consent/request?consent_challenge=c1", "")
}

// metadataDeny는 metadataCall로 인가 요청을 거부한 응답과 수락·거부다.
func metadataDeny(t *testing.T, session string) (result, []put) {
	t.Helper()
	return metadataCall(t, session, "POST", "/consent", `{"consent_challenge":"c1","accept":false}`)
}

// noSecondFactorSessions는 subject인 회원의 세션이지만 2단계 인증을 거치지 않은 세션이다.
var noSecondFactorSessions = map[string]string{
	"2단계 인증 없는 AAL1 세션":                sessionWith("identity-1", "aal1", "password", time.Second),
	"AAL1인데 TOTP가 있는 세션":               sessionWith("identity-1", "aal1", "totp", time.Second),
	"AAL2인데 2단계 인증 방법이 없는 세션":          sessionWith("identity-1", "aal2", "password", time.Second, "code", time.Second),
	"AAL2인데 TOTP나 복구 코드가 아닌 방법만 있는 세션": sessionWith("identity-1", "aal2", "password", time.Second, "webauthn", time.Second),
}

// secondFactorRequiredJSON은 2단계 인증을 거치지 않은 회원의 세션에 인가 서비스가 답하는 본문이다.
const secondFactorRequiredJSON = `{"error":{"id":"second_factor_required","code":403,"status":"Forbidden",` +
	`"reason":"2단계 인증을 마친 뒤 다시 시도하세요."}}`

func TestStartMetadataClientSecondFactor(t *testing.T) {
	for name, session := range noSecondFactorSessions {
		t.Run(name+"의 브라우저로 온 https client_id 클라이언트의 인가 요청은 거부하지 않고 인가 화면으로 보낸다", func(t *testing.T) {
			resp, puts := metadataStart(t, session)
			require.Equal(t, 303, resp.status, "응답 %+v", resp)
			require.Equal(t, "https://app.example.com/consent?consent_challenge=c1", resp.location)
			require.Empty(t, puts)
		})
	}
	t.Run("인가 화면 주소가 없으면 2단계 인증 없는 세션의 인가 요청은 access_denied로 거부한다", func(t *testing.T) {
		m := metadataRequest{scope: []string{"mcp:read"}, query: redirectTo("https://app.example.com/cb")}
		f := &fakeOry{requests: map[string]string{"c1": m.json()},
			sessions: map[string]string{"ory_kratos_session=me": sessionWith("identity-1", "aal1", "password", time.Second)}}
		resp := request(t, "GET", newTestService(t, f, "")+"/consent?consent_challenge=c1", http.Header{"Cookie": {"ory_kratos_session=me"}}, "")
		require.Equal(t, 303, resp.status, "응답 %+v", resp)
		assertRejected(t, f.taken())
	})
	t.Run("다른 사용자가 2단계 인증을 마친 세션의 브라우저로 온 요청은 access_denied로 거부한다", func(t *testing.T) {
		resp, puts := metadataStart(t, secondFactorSession("identity-2", "totp"))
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
		t.Run(""+method+"로 2단계 인증을 마친 subject의 세션이면 인가 화면으로 보낸다", func(t *testing.T) {
			resp, puts := metadataStart(t, secondFactorSession("identity-1", method))
			require.Equal(t, 303, resp.status, "응답 %+v", resp)
			require.Equal(t, "https://app.example.com/consent?consent_challenge=c1", resp.location)
			require.Empty(t, puts)
		})
	}
}

func TestSecondFactorRequired(t *testing.T) {
	for name, session := range noSecondFactorSessions {
		for action, call := range map[string]func(*testing.T, string) (result, []put){
			"인가 요청 값을 읽으면": metadataDescribe, "인가를 수락하면": metadataDecide,
		} {
			t.Run(name+"으로 https client_id 클라이언트의 "+action+" 403 second_factor_required로 답하고 수락·거부하지 않는다", func(t *testing.T) {
				resp, puts := call(t, session)
				require.Equal(t, 403, resp.status, "응답 %+v", resp)
				require.Equal(t, secondFactorRequiredJSON, resp.body)
				require.Empty(t, puts)
			})
		}
	}
}

func TestDescribeMetadataClientSecondFactor(t *testing.T) {
	t.Run("다른 사용자가 2단계 인증을 마친 세션으로 읽으면 403 consent_forbidden으로 답한다", func(t *testing.T) {
		resp, _ := metadataDescribe(t, secondFactorSession("identity-2", "totp"))
		require.Equal(t, 403, resp.status, "응답 %+v", resp)
		require.Equal(t, forbiddenJSON, resp.body)
	})
	t.Run("2단계 인증을 마친 subject의 세션으로 읽으면 200으로 답한다", func(t *testing.T) {
		resp, _ := metadataDescribe(t, secondFactorSession("identity-1", "totp"))
		require.Equal(t, 200, resp.status, "응답 %+v", resp)
	})
}

func TestDecideMetadataClientSecondFactor(t *testing.T) {
	for name, session := range noSecondFactorSessions {
		t.Run(name+"으로 https client_id 클라이언트의 인가를 거부하면 access_denied로 거부한다", func(t *testing.T) {
			resp, puts := metadataDeny(t, session)
			require.Equal(t, 200, resp.status, "응답 %+v", resp)
			assertRejected(t, puts)
		})
	}
	t.Run("다른 사용자의 세션으로 수락하면 수락·거부하지 않고 403 consent_forbidden으로 응답한다", func(t *testing.T) {
		resp, puts := metadataDecide(t, secondFactorSession("identity-2", "totp"))
		require.Equal(t, 403, resp.status, "응답 %+v", resp)
		require.Equal(t, forbiddenJSON, resp.body)
		require.Empty(t, puts)
	})
	for name, session := range map[string]string{
		"30일 전에 TOTP로": sessionWith("identity-1", "aal2", "password", 720*time.Hour, "totp", 720*time.Hour),
		"마친 시각 없이 TOTP로": `{"identity":{"id":"identity-1","schema_id":"default"},"authenticator_assurance_level":"aal2",` +
			`"authentication_methods":[{"method":"totp"}]}`,
	} {
		t.Run(name+" 2단계 인증을 거친 AAL2 세션으로 수락하면 수락한다", func(t *testing.T) {
			resp, puts := metadataDecide(t, session)
			require.Equal(t, 200, resp.status, "응답 %+v", resp)
			require.Len(t, puts, 1)
			require.Equal(t, "accept", puts[0].action)
		})
	}
	for _, method := range []string{"totp", "lookup_secret"} {
		t.Run(""+method+"로 2단계 인증을 마친 subject의 세션으로 수락하면 수락한다", func(t *testing.T) {
			resp, puts := metadataDecide(t, secondFactorSession("identity-1", method))
			require.Equal(t, 200, resp.status, "응답 %+v", resp)
			require.Len(t, puts, 1)
			require.Equal(t, "accept", puts[0].action)
		})
	}
	t.Run("인가 요청 값을 읽고 second_factor_required를 받은 세션으로 그대로 수락해도 403 second_factor_required로 답한다", func(t *testing.T) {
		m := metadataRequest{scope: []string{"mcp:read"}, query: redirectTo("https://app.example.com/cb")}
		f := &fakeOry{requests: map[string]string{"c1": m.json()},
			sessions: map[string]string{"ory_kratos_session=me": sessionWith("identity-1", "aal1", "password", time.Second)}}
		address := newTestService(t, f, "")
		read := request(t, "GET", address+"/consent/request?consent_challenge=c1", http.Header{"Cookie": {"ory_kratos_session=me"}}, "")
		decided := requestPost(t, address, `{"consent_challenge":"c1","accept":true,"write":true}`)
		for _, resp := range []result{read, decided} {
			require.Equal(t, 403, resp.status, "응답 %+v", resp)
			require.Equal(t, secondFactorRequiredJSON, resp.body)
		}
		require.Empty(t, f.taken())
	})
}

func TestAAL2RequiredSession(t *testing.T) {
	t.Run("Kratos가 2단계 인증을 요구하는 세션은 계정을 알 수 없어 https client_id 클라이언트의 인가 요청을 access_denied로 거부한다", func(t *testing.T) {
		resp, puts := metadataStart(t, aal2Required)
		require.Equal(t, 303, resp.status, "응답 %+v", resp)
		assertRejected(t, puts)
	})
	t.Run("Kratos가 2단계 인증을 요구하는 세션으로 인가 요청 값을 읽거나 수락하면 403 consent_forbidden으로 답한다", func(t *testing.T) {
		read, _ := metadataDescribe(t, aal2Required)
		decided, puts := metadataDecide(t, aal2Required)
		for _, resp := range []result{read, decided} {
			require.Equal(t, 403, resp.status, "응답 %+v", resp)
			require.Equal(t, forbiddenJSON, resp.body)
		}
		require.Empty(t, puts)
	})
}
