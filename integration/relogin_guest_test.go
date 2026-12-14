//go:build integration

package integration

import (
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// activeSessions는 Kratos 관리 API로 읽은 identity의 세션 중 active인 세션 수다.
func activeSessions(t *testing.T, identityID string) int {
	t.Helper()
	var sessions []struct {
		Active bool `json:"active"`
	}
	getJSON(t, kratosAdmin+"/admin/identities/"+identityID+"/sessions", &sessions)
	n := 0
	for _, s := range sessions {
		if s.Active {
			n++
		}
	}
	return n
}

// guestBrowser는 게스트 G로 Kratos에만 로그인한 브라우저와 G의 handle, identity id다.
func guestBrowser(t *testing.T) (b *browser, handle, id string) {
	t.Helper()
	handle = strconv.FormatInt(time.Now().UnixNano(), 36) + "@guest.invalid"
	id = newGuestIdentity(t, handle, "민수")
	b = newBrowser(t)
	resp := browserLogin(t, b, "", handle, http.Header{"X-Turnstile-Token": {"accept-" + handle}})
	require.Equal(t, 200, resp.status, "게스트 로그인 응답 %s", resp.body)
	require.Equal(t, 200, b.whoami(t), "게스트 로그인 뒤 whoami")
	return b, handle, id
}

// loginFlowFor는 b로 a의 인가 요청을 보내 받은 login_challenge로 Kratos 브라우저 로그인 플로우를 만든다.
func (a authorization) loginFlowFor(t *testing.T, b *browser) (browserFlow, loginFlowView) {
	t.Helper()
	_, challenge := a.loginChallenge(t, b)
	flow := newBrowserFlow(t, b, "login", "login_challenge="+challenge)
	return flow, viewLoginFlow(t, flow)
}

// submitAs는 b로 flow에 identifier의 비밀번호 로그인을 제출하고 redirect_uri까지 따라가, 다시 거친 로그인 화면 수와
// redirect_uri의 code를 반환한다.
func submitAs(t *testing.T, b *browser, flow browserFlow, identifier string) (rounds int, code string) {
	t.Helper()
	resp := flow.submitJSON(t, b, nil, map[string]any{"method": "password", "identifier": identifier, "password": password})
	rounds, query := signInFrom(t, b, locationChange(t, resp), identifier)
	return rounds, query.Get("code")
}

// loginFlowView는 Kratos 로그인 플로우 응답에서 refresh와 화면 노드를 읽은 것이다.
type loginFlowView struct {
	Refresh bool `json:"refresh"`
	UI      struct {
		Nodes []struct {
			Group      string `json:"group"`
			Attributes struct {
				Name  string `json:"name"`
				Type  string `json:"type"`
				Value any    `json:"value"`
			} `json:"attributes"`
		} `json:"nodes"`
	} `json:"ui"`
}

// viewLoginFlow는 플로우를 만든 응답 f.raw를 읽는다.
func viewLoginFlow(t *testing.T, f browserFlow) loginFlowView {
	t.Helper()
	var view loginFlowView
	require.NoError(t, json.Unmarshal([]byte(f.raw.body), &view), "로그인 플로우 %s", f.raw.body)
	return view
}

// groups는 노드의 group을 중복 없이 정렬한 목록이다.
func (v loginFlowView) groups() []string {
	var out []string
	for _, n := range v.UI.Nodes {
		if !slices.Contains(out, n.Group) {
			out = append(out, n.Group)
		}
	}
	slices.Sort(out)
	return out
}

// input은 이름이 name인 노드의 type과 값이다. 없으면 빈 문자열과 nil이다.
func (v loginFlowView) input(name string) (kind string, value any) {
	for _, n := range v.UI.Nodes {
		if n.Attributes.Name == name {
			return n.Attributes.Type, n.Attributes.Value
		}
	}
	return "", nil
}

func TestEnvoyWithHydraReloginGuest(t *testing.T) {
	keys, fresh := startLogoutHydra(t)
	fresh.prompt = "login"

	t.Run("게스트 G의 Kratos 세션이 남은 브라우저에서 prompt=login으로 인가 요청을 보내면 Kratos가 G의 재인증 플로우를 만들고, 거기에 B로 로그인하면 B의 토큰을 받는다", func(t *testing.T) {
		b, handle, idG := guestBrowser(t)
		emailB, idB := newNamedMember(t, "회원")

		flow, view := fresh.loginFlowFor(t, b)

		require.True(t, view.Refresh, "refresh")
		require.Equal(t, []string{"default", "password"}, view.groups())
		kind, value := view.input("identifier")
		require.Equal(t, "hidden", kind, "identifier 노드의 type")
		require.Equal(t, handle, value, "identifier 노드의 값")
		rounds, code := submitAs(t, b, flow, emailB)
		require.Equal(t, 0, rounds, "다시 거친 로그인 화면 수")
		require.Equal(t, idB, fresh.subject(t, code, keys))
		whoami := b.do(t, "GET", envoyURL+"/identity/sessions/whoami", http.Header{"Accept": {"application/json"}}, "")
		var session struct{ Identity struct{ ID string } }
		require.NoError(t, json.Unmarshal([]byte(whoami.body), &session), "whoami %s", whoami.body)
		require.Equal(t, idB, session.Identity.ID, "브라우저의 Kratos 세션")
		require.Equal(t, 1, activeSessions(t, idG), "브라우저가 놓은 G의 Kratos 세션은 active로 남음")
	})

	t.Run("게스트 G가 Kratos에서 로그아웃한 브라우저에서 prompt=login으로 인가 요청을 보내면 Kratos가 빈 로그인 플로우를 만들고, B가 로그인하면 로그인 화면을 한 번 거쳐 B의 토큰을 받는다", func(t *testing.T) {
		b, _, _ := guestBrowser(t)
		kratosLogout(t, b)
		emailB, idB := newNamedMember(t, "회원")

		flow, view := fresh.loginFlowFor(t, b)

		require.False(t, view.Refresh, "refresh")
		require.Equal(t, []string{"default", "password"}, view.groups())
		kind, value := view.input("identifier")
		require.Equal(t, "text", kind, "identifier 노드의 type")
		require.Empty(t, value, "identifier 노드의 값")
		rounds, code := submitAs(t, b, flow, emailB)
		require.Equal(t, 0, rounds, "다시 거친 로그인 화면 수")
		require.Equal(t, idB, fresh.subject(t, code, keys))
	})
}
