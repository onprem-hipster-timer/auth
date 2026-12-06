//go:build integration

package integration

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/stretchr/testify/require"
)

// signedInMember는 새 회원으로 새 브라우저에서 a의 인가 요청을 마치고, 그 브라우저와 회원의 id, 받은 리프레시 토큰을 반환한다.
func signedInMember(t *testing.T, a authorization) (b *browser, id, refreshToken string) {
	t.Helper()
	email, id := newNamedMember(t, "회원")
	b = newBrowser(t)
	_, query := a.signIn(t, b, email)
	got := a.exchange(t, query.Get("code"))
	require.NotEmpty(t, got.RefreshToken, "토큰 응답: %+v", got)
	return b, id, got.RefreshToken
}

// approvedClients는 Hydra 관리 API에 직접 요청한 subject의 인가 세션마다의 client_id다.
func approvedClients(t *testing.T, subject string) []string {
	t.Helper()
	var sessions []struct {
		Request struct {
			Client struct {
				ClientID string `json:"client_id"`
			} `json:"client"`
		} `json:"consent_request"`
	}
	getJSON(t, hydraAdmin+"/admin/oauth2/auth/sessions/consent?"+url.Values{"subject": {subject}}.Encode(), &sessions)
	out := []string{}
	for _, s := range sessions {
		out = append(out, s.Request.Client.ClientID)
	}
	return out
}

// revokeConsent는 x로 query의 인가 세션 철회를 요청한 응답이다.
func revokeConsent(t *testing.T, x adminAccess, query url.Values) reply {
	t.Helper()
	return x.do(t, "DELETE", "/identity/admin/oauth2/auth/sessions/consent?"+query.Encode(), "")
}

// testHydraAdminOperations는 x로 보낸 Hydra 관리 API 요청이 실제 Hydra에서 승인, 토큰, 기억한 로그인을 철회하는지 검사한다.
func testHydraAdminOperations(t *testing.T, x adminAccess) {
	a := newAuthorization(t, true)

	t.Run(x.name+"로 subject의 승인을 모두 철회하면 Hydra의 승인 목록이 비고 전에 받은 리프레시 토큰으로 갱신되지 않는다", func(t *testing.T) {
		_, id, token := signedInMember(t, a)
		require.Equal(t, []string{a.clientID}, approvedClients(t, id))
		resp := revokeConsent(t, x, url.Values{"subject": {id}, "all": {"true"}})
		require.Equal(t, 204, resp.status, "철회 응답: %+v", resp)
		require.Empty(t, approvedClients(t, id))
		again, _ := refreshed(t, a.clientID, token)
		require.Equal(t, 400, again.status, "갱신 응답: %s", again.body)
		require.Contains(t, again.body, `"invalid_grant"`)
	})

	t.Run(x.name+"로 한 클라이언트의 승인만 철회하면 다른 클라이언트의 승인과 리프레시 토큰은 그대로다", func(t *testing.T) {
		other := newAuthorization(t, true)
		email, id := newNamedMember(t, "회원")
		_, query := a.signIn(t, newBrowser(t), email)
		token := a.exchange(t, query.Get("code")).RefreshToken
		_, query = other.signIn(t, newBrowser(t), email)
		otherToken := other.exchange(t, query.Get("code")).RefreshToken
		require.ElementsMatch(t, []string{a.clientID, other.clientID}, approvedClients(t, id))
		resp := revokeConsent(t, x, url.Values{"subject": {id}, "client": {a.clientID}})
		require.Equal(t, 204, resp.status, "철회 응답: %+v", resp)
		require.Equal(t, []string{other.clientID}, approvedClients(t, id))
		revoked, _ := refreshed(t, a.clientID, token)
		require.Equal(t, 400, revoked.status, "철회한 클라이언트의 갱신 응답: %s", revoked.body)
		kept, _ := refreshed(t, other.clientID, otherToken)
		require.Equal(t, 200, kept.status, "다른 클라이언트의 갱신 응답: %s", kept.body)
	})

	t.Run(x.name+"로 subject의 로그인 세션을 철회하면 Hydra가 로그인을 기억하지 않아 새 인가 요청이 로그인 화면을 거친다", func(t *testing.T) {
		b, id, _ := signedInMember(t, a)
		require.True(t, rememberedLogin(t, a, b), "철회 전 Hydra가 로그인을 기억함")
		resp := x.do(t, "DELETE", "/identity/admin/oauth2/auth/sessions/login?"+url.Values{"subject": {id}}.Encode(), "")
		require.Equal(t, 204, resp.status, "철회 응답: %+v", resp)
		require.False(t, rememberedLogin(t, a, b), "철회 뒤 Hydra가 로그인을 기억함")
	})

	t.Run(x.name+"로 승인도 로그인 세션도 없는 subject를 철회해도 204로 응답한다", func(t *testing.T) {
		_, id := newNamedMember(t, "회원")
		require.Equal(t, 204, revokeConsent(t, x, url.Values{"subject": {id}, "all": {"true"}}).status)
		resp := x.do(t, "DELETE", "/identity/admin/oauth2/auth/sessions/login?"+url.Values{"subject": {id}}.Encode(), "")
		require.Equal(t, 204, resp.status, "철회 응답: %+v", resp)
	})
}

// refusedHydraAdminRequests는 관리 경로가 Hydra 관리 API로 전달하지 않고 Envoy가 404로 응답해야 하는 요청이다. {id}는 승인이 있는
// subject로 바꾼다.
var refusedHydraAdminRequests = []struct{ method, path string }{
	{"GET", "/identity/admin/oauth2/auth/sessions/consent?subject={id}"},
	{"GET", "/identity/admin/oauth2/auth/sessions/login?subject={id}"},
	{"POST", "/identity/admin/oauth2/auth/sessions/consent?subject={id}&all=true"},
	{"DELETE", "/identity/admin/oauth2/auth/sessions/consent/?subject={id}&all=true"},
	{"DELETE", "/identity/admin/oauth2/auth/sessions/login/?subject={id}"},
	{"DELETE", "/identity/admin/oauth2/auth/sessions/Consent?subject={id}&all=true"},
	{"DELETE", "/identity/admin/oauth2/auth/sessions/Login?subject={id}"},
	{"DELETE", "/identity/Admin/oauth2/auth/sessions/consent?subject={id}&all=true"},
	{"DELETE", "/identity/admin/oauth2/auth/sessions/consent/x?subject={id}&all=true"},
	{"GET", "/identity/admin/clients"},
	{"DELETE", "/identity/admin/clients/x"},
	{"DELETE", "/identity/admin/oauth2/tokens?client_id=x"},
	{"GET", "/identity/admin/keys/hydra.jwt.access-token"},
	{"PUT", "/identity/admin/oauth2/auth/requests/consent/accept?consent_challenge=x"},
}

// testHydraAdminRefusals는 x로 보낸 refusedHydraAdminRequests가 본문 없는 404이고 subject의 승인이 그대로인지 검사한다. Hydra의
// 404는 본문이 있다.
func testHydraAdminRefusals(t *testing.T, x adminAccess) {
	a := newAuthorization(t, true)
	_, id, _ := signedInMember(t, a)
	for _, r := range refusedHydraAdminRequests {
		t.Run(x.name+"로 보낸 "+r.method+" "+r.path+" 요청은 404로 응답하고 승인을 지우지 않는다", func(t *testing.T) {
			resp := x.do(t, r.method, replaceID(r.path, id), "")
			require.NoError(t, resp.err, "응답 %+v", resp)
			require.Equal(t, 404, resp.status, "응답 %+v", resp)
			require.Empty(t, resp.body)
			require.Equal(t, []string{a.clientID}, approvedClients(t, id))
		})
	}
}

func replaceID(path, id string) string {
	u, _ := url.Parse(path)
	q := u.Query()
	for k, v := range q {
		if len(v) == 1 && v[0] == "{id}" {
			q.Set(k, id)
		}
	}
	u.RawQuery = q.Encode()
	return u.String()
}

func TestEnvoyWithFeaturesHydraAdminListener(t *testing.T) {
	startIssuer(t)
	startKratosPolicy(t)
	startHooks(t)
	listener := adminAccess{name: "관리 리스너", base: adminURL, header: http.Header{}}
	testHydraAdminOperations(t, listener)
	testHydraAdminRefusals(t, listener)
}

func TestEnvoyWithFeaturesHydraAdminToken(t *testing.T) {
	issuer := startIssuer(t)
	startKratosPolicy(t)
	startHooks(t)
	token := issuer.token(t, claims(nil))
	waitForJWKS(t, token)
	public := adminAccess{name: "공개 리스너의 관리 경로", base: envoyURL, header: bearer(token)}
	testHydraAdminOperations(t, public)
	testHydraAdminRefusals(t, public)

	t.Run("공개 리스너의 /admin/oauth2/auth/sessions/consent는 유효한 토큰이 있어도 Hydra 공개 API가 404로 응답하고 승인을 지우지 않는다", func(t *testing.T) {
		a := newAuthorization(t, true)
		_, id, _ := signedInMember(t, a)
		resp := send(t, "DELETE", "/admin/oauth2/auth/sessions/consent?"+url.Values{"subject": {id}, "all": {"true"}}.Encode(), bearer(token), "")
		require.Equal(t, 404, resp.status, "응답 %s", resp.body)
		require.Contains(t, resp.body, "404 - Route not found")
		require.Equal(t, []string{a.clientID}, approvedClients(t, id))
	})

	a := newAuthorization(t, true)
	_, id, _ := signedInMember(t, a)
	for _, c := range []struct {
		name   string
		header http.Header
		status int
	}{
		{"토큰 없이", http.Header{}, 401},
		{"sub가 허용 목록에 없는 토큰으로", bearer(issuer.token(t, claims(map[string]any{"sub": "someone"}))), 403},
	} {
		for _, kind := range []string{"consent", "login"} {
			t.Run(c.name+" 보낸 "+kind+" 철회 요청은 Envoy가 거부하고 승인을 지우지 않는다", func(t *testing.T) {
				refused := adminAccess{name: c.name, base: envoyURL, header: c.header}
				resp := refused.do(t, "DELETE", "/identity/admin/oauth2/auth/sessions/"+kind+"?"+url.Values{"subject": {id}, "all": {"true"}}.Encode(), "")
				require.Equal(t, c.status, resp.status, "응답 %+v", resp)
				require.Equal(t, []string{a.clientID}, approvedClients(t, id))
			})
		}
	}
}
