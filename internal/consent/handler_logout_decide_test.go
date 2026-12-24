package consent_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/clientid/clientconfig"
	"github.com/onprem-hipster-timer/auth/internal/clientid/oauthflow"
)

// urlClientID는 urlClientLogouts의 l1을 시작한 클라이언트의 client_id다.
const urlClientID = "https://app.example.com/client.json"

// logoutOry는 로그아웃 요청은 logouts로, Kratos 세션은 sessions(fakeOry.sessions)로 답하는 Hydra와 Kratos 자리다.
func logoutOry(logouts *fakeLogouts, sessions map[string]string) http.Handler {
	ory := &fakeOry{sessions: sessions}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/admin/oauth2/auth/requests/logout") {
			logouts.ServeHTTP(w, r)
			return
		}
		ory.ServeHTTP(w, r)
	})
}

// memberSessions는 ory_kratos_session=me와 st-me가 identity-1, ory_kratos_session=other가 identity-2의 세션이다. 모두 2단계 인증을
// 거치지 않은 세션이다.
var memberSessions = map[string]string{
	"ory_kratos_session=me": "identity-1", "st-me": "identity-1", "ory_kratos_session=other": "identity-2",
}

// logoutScreen은 인가 화면 주소가 있는 Service에 logouts의 로그아웃 요청에 대한 method path(body)를 header로 보낸 응답이다.
func logoutScreen(t *testing.T, logouts *fakeLogouts, method, path string, header http.Header, body string) result {
	t.Helper()
	address := newTestService(t, logoutOry(logouts, memberSessions), "https://app.example.com/consent")
	return request(t, method, address+path, header, body)
}

// logoutClientJSON은 client_id가 urlClientID이고 문서의 이름이 앱이며 redirect URI가 uris인 클라이언트의 로그아웃 요청 본문이다.
func logoutClientJSON(uris string) string {
	return `{"challenge":"l1","subject":"identity-1","sid":"sid-1","rp_initiated":true,"client":{"client_id":"` + urlClientID +
		`","client_name":"앱","owner":"` + oauthflow.Owner + `","redirect_uris":` + uris + `}}`
}

func TestLogoutWithScreen(t *testing.T) {
	t.Run("client_id가 https 주소인 클라이언트가 시작한 로그아웃 요청은 수락·거부하지 않고 logout_challenge를 붙인 인가 화면 주소로 303 응답한다", func(t *testing.T) {
		f := urlClientLogouts()
		resp := request(t, "GET", newTestService(t, f, "https://app.example.com/consent?lang=ko")+"/consent/logout?logout_challenge=l1", nil, "")
		require.Equal(t, 303, resp.status, "응답 %+v", resp)
		require.Equal(t, "https://app.example.com/consent?lang=ko&logout_challenge=l1", resp.location)
		require.Empty(t, f.taken())
	})
	t.Run("인가 화면 주소가 있어도 등록한 클라이언트가 id_token_hint로 시작한 로그아웃 요청은 바로 수락한다", func(t *testing.T) {
		f := rpLogouts()
		resp := request(t, "GET", newTestService(t, f, "https://app.example.com/consent")+"/consent/logout?logout_challenge=l1", nil, "")
		require.Equal(t, 303, resp.status, "응답 %+v", resp)
		require.Equal(t, logoutVerifierURL("l1"), resp.location)
		require.Equal(t, []string{"accept l1"}, f.taken())
	})
	t.Run("인가 화면 주소가 있어도 id_token_hint 없이 시작한 로그아웃 요청은 거부하고 400 id_token_hint_required로 응답한다", func(t *testing.T) {
		f := &fakeLogouts{requests: map[string]string{"l1": logoutRequestJSON(false)}}
		resp := request(t, "GET", newTestService(t, f, "https://app.example.com/consent")+"/consent/logout?logout_challenge=l1", nil, "")
		require.Equal(t, 400, resp.status, "응답 %+v", resp)
		require.Equal(t, []string{"reject l1"}, f.taken())
	})
	t.Run("인가 화면 주소가 없으면 client_id가 https 주소인 클라이언트가 시작한 로그아웃 요청은 거부하고 이동 없이 403 logout_not_allowed로 응답한다", func(t *testing.T) {
		f := urlClientLogouts()
		resp := logout(t, f, "?logout_challenge=l1")
		require.Equal(t, 403, resp.status, "응답 %+v", resp)
		require.Empty(t, resp.location)
		require.Equal(t, logoutNotAllowedJSON, resp.body)
		require.Equal(t, []string{"reject l1"}, f.taken())
	})
}

func TestDescribeLogout(t *testing.T) {
	const path = "/consent/logout/request?logout_challenge=l1"
	trusted := clientconfig.Default()
	trusted.Trusted = []string{urlClientID}
	for name, c := range map[string]struct {
		settings clientconfig.Settings
		uris     string
		want     string
	}{
		"믿는 클라이언트가 아니면 client_name이 비고 밝힌 이름만 있다": {clientconfig.Default(), `["https://app.example.com/cb"]`,
			`"client_name":"","client_id_metadata":{"trusted":false`},
		"믿는 클라이언트이면 client_name이 있다": {trusted, `["https://app.example.com/cb"]`,
			`"client_name":"앱","client_id_metadata":{"trusted":true`},
		"믿는 클라이언트여도 루프백 redirect URI가 등록되어 있으면 client_name이 비어 있다": {trusted, `["https://app.example.com/cb","http://127.0.0.1/cb"]`,
			`"client_name":"","client_id_metadata":{"trusted":false`},
	} {
		t.Run(name, func(t *testing.T) {
			f := &fakeLogouts{requests: map[string]string{"l1": logoutClientJSON(c.uris)}}
			address := newTestServiceWith(t, logoutOry(f, memberSessions), "https://app.example.com/consent", c.settings)
			for _, header := range []http.Header{{"Cookie": {"ory_kratos_session=me"}}, {"X-Session-Token": {"st-me"}}} {
				resp := request(t, "GET", address+path, header, "")
				require.Equal(t, 200, resp.status, "응답 %+v", resp)
				require.Equal(t, `{"client_id":"`+urlClientID+`",`+c.want+`,"client_id_host":"app.example.com","declared_name":"앱"}}`, resp.body)
			}
			require.Empty(t, f.taken())
		})
	}
	for _, query := range []string{"", "?logout_challenge=", "?consent_challenge=l1"} {
		t.Run("logout_challenge가 없거나 빈 값인 요청 "+query+"는 400 invalid_logout_challenge로 응답한다", func(t *testing.T) {
			resp := logoutScreen(t, urlClientLogouts(), "GET", "/consent/logout/request"+query, meCookie, "")
			require.Equal(t, 400, resp.status, "응답 %+v", resp)
			require.Contains(t, resp.body, `"id":"invalid_logout_challenge","code":400`)
		})
	}
}

func TestDecideLogout(t *testing.T) {
	t.Run("수락하면 한 번 수락하고 200과 Hydra가 반환한 redirect_to로 응답한다", func(t *testing.T) {
		f := urlClientLogouts()
		resp := logoutScreen(t, f, "POST", "/consent/logout", jsonHeader("Cookie", "ory_kratos_session=me"), `{"logout_challenge":"l1","accept":true}`)
		require.Equal(t, 200, resp.status, "응답 %+v", resp)
		require.JSONEq(t, `{"redirect_to":"`+logoutVerifierURL("l1")+`"}`, resp.body)
		require.Equal(t, []string{"accept l1"}, f.taken())
	})
	t.Run("거부하면 한 번 거부하고 본문 없이 204로 응답한다", func(t *testing.T) {
		f := urlClientLogouts()
		resp := logoutScreen(t, f, "POST", "/consent/logout", jsonHeader("X-Session-Token", "st-me"), `{"logout_challenge":"l1","accept":false}`)
		require.Equal(t, result{status: 204}, resp)
		require.Equal(t, []string{"reject l1"}, f.taken())
	})
	t.Run("거부한 로그아웃 요청을 수락하면 404 invalid_logout_challenge로 응답하고 수락하지 않는다", func(t *testing.T) {
		f := urlClientLogouts()
		address := newTestService(t, logoutOry(f, memberSessions), "https://app.example.com/consent") + "/consent/logout"
		header := jsonHeader("Cookie", "ory_kratos_session=me")
		request(t, "POST", address, header, `{"logout_challenge":"l1","accept":false}`)
		f.taken()
		resp := request(t, "POST", address, header, `{"logout_challenge":"l1","accept":true}`)
		require.Equal(t, 404, resp.status, "응답 %+v", resp)
		require.Contains(t, resp.body, `"id":"invalid_logout_challenge","code":404`)
		require.Empty(t, f.taken())
	})
	for _, accept := range []string{"true", "false"} {
		t.Run("Hydra가 결정(accept "+accept+")에 500으로 답하면 502로 응답한다", func(t *testing.T) {
			f := urlClientLogouts()
			f.put = 500
			assertUnavailable(t, logoutScreen(t, f, "POST", "/consent/logout", jsonHeader("Cookie", "ory_kratos_session=me"),
				`{"logout_challenge":"l1","accept":`+accept+`}`))
		})
	}
	for name, c := range map[string]struct{ contentType, body string }{
		"JSON이 아닌 본문":              {"application/json", `logout_challenge=l1&accept=true`},
		"Content-Type이 JSON이 아닌":   {"text/plain", `{"logout_challenge":"l1","accept":true}`},
		"accept가 없는 본문":            {"application/json", `{"logout_challenge":"l1"}`},
		"accept가 불리언이 아닌 본문":       {"application/json", `{"logout_challenge":"l1","accept":"true"}`},
		"logout_challenge가 없는 본문":  {"application/json", `{"accept":true}`},
		"consent_challenge만 있는 본문": {"application/json", `{"consent_challenge":"l1","accept":true}`},
	} {
		t.Run(name+" 요청은 수락·거부하지 않고 400 invalid_request_body로 응답한다", func(t *testing.T) {
			f := urlClientLogouts()
			header := http.Header{"Content-Type": {c.contentType}, "Cookie": {"ory_kratos_session=me"}}
			resp := logoutScreen(t, f, "POST", "/consent/logout", header, c.body)
			require.Equal(t, 400, resp.status, "응답 %+v", resp)
			require.Equal(t, invalidBodyJSON, resp.body)
			require.Empty(t, f.taken())
		})
	}
}

// logoutScreenCalls는 인가 화면이 로그아웃 요청 l1에 보내는 요청 전부다. 이름마다 메서드, 경로, 본문이다.
var logoutScreenCalls = map[string][3]string{
	"읽기": {"GET", "/consent/logout/request?logout_challenge=l1", ""},
	"수락": {"POST", "/consent/logout", `{"logout_challenge":"l1","accept":true}`},
	"거부": {"POST", "/consent/logout", `{"logout_challenge":"l1","accept":false}`},
}

func TestLogoutScreenRefusals(t *testing.T) {
	const screen = "https://app.example.com/consent"
	const notFound = `"id":"invalid_logout_challenge","code":404`
	pending := logoutClientJSON(`[]`)
	for name, c := range map[string]struct {
		request, uiURL, cookie string
		status                 int
		body                   string
	}{
		"세션이 없는":             {pending, screen, "", 403, forbiddenJSON},
		"Kratos가 모르는 세션의":    {pending, screen, "ory_kratos_session=unknown", 403, forbiddenJSON},
		"다른 계정의 세션인":         {pending, screen, "ory_kratos_session=other", 403, forbiddenJSON},
		"등록한 클라이언트가 시작한 요청의": {logoutRequestJSON(true), screen, "ory_kratos_session=me", 404, notFound},
		"client_id가 https 주소인 등록한 클라이언트의": {strings.Replace(logoutRequestJSON(true), `"client-1"`, `"`+urlClientID+`"`, 1), screen,
			"ory_kratos_session=me", 404, notFound},
		"id_token_hint 없이 시작한 요청의": {strings.Replace(pending, `"rp_initiated":true`, `"rp_initiated":false`, 1), screen,
			"ory_kratos_session=me", 404, notFound},
		"인가 화면 주소가 없는 서비스에 보낸": {pending, "", "ory_kratos_session=me", 404, notFound},
	} {
		for call, sent := range logoutScreenCalls {
			t.Run(name+" "+call+" 요청은 수락·거부하지 않고 거절한다", func(t *testing.T) {
				f := &fakeLogouts{requests: map[string]string{"l1": c.request}}
				header := jsonHeader()
				if c.cookie != "" {
					header.Set("Cookie", c.cookie)
				}
				resp := request(t, sent[0], newTestService(t, logoutOry(f, memberSessions), c.uiURL)+sent[1], header, sent[2])
				require.Equal(t, c.status, resp.status, "응답 %+v", resp)
				require.Contains(t, resp.body, c.body)
				require.Empty(t, f.taken())
			})
		}
	}
	for call, sent := range logoutScreenCalls {
		t.Run("Hydra가 알 수 없는 logout_challenge의 "+call+" 요청은 404 invalid_logout_challenge로 응답한다", func(t *testing.T) {
			resp := logoutScreen(t, &fakeLogouts{}, sent[0], sent[1], jsonHeader("Cookie", "ory_kratos_session=me"), sent[2])
			require.Equal(t, 404, resp.status, "응답 %+v", resp)
			require.Contains(t, resp.body, notFound)
		})
	}
}
