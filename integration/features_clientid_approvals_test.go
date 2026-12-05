//go:build integration

package integration

import (
	"encoding/json"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// approvalList는 GET layout.ApprovalsPath의 응답 본문이다.
type approvalList struct {
	Approvals []struct {
		ClientID     string    `json:"client_id"`
		ClientName   string    `json:"client_name"`
		GrantedScope []string  `json:"granted_scope"`
		HandledAt    time.Time `json:"handled_at"`
		Metadata     *struct {
			Trusted      bool   `json:"trusted"`
			ClientIDHost string `json:"client_id_host"`
			DeclaredName string `json:"declared_name"`
			ReadGranted  bool   `json:"read_granted"`
			WriteGranted bool   `json:"write_granted"`
		} `json:"client_id_metadata"`
	} `json:"approvals"`
}

// approvalsOf는 b의 세션으로 요청한 승인 목록이다.
func approvalsOf(t *testing.T, b *browser) approvalList {
	t.Helper()
	resp := consentAPI(t, b, "GET", layout.ApprovalsPath, "")
	require.Equal(t, 200, resp.status, "목록 응답: %s", resp.body)
	var out approvalList
	require.NoError(t, json.Unmarshal([]byte(resp.body), &out), "목록 응답: %s", resp.body)
	return out
}

// approvedRefreshToken은 b로 a의 인가 요청을 identifier(TOTP 비밀 값 secret)로 로그인해 쓰기 없이 수락하고 받은 리프레시 토큰이다.
func (a metadataAuthorization) approvedRefreshToken(t *testing.T, b *browser, identifier, secret string) string {
	t.Helper()
	code := a.decide(t, b, a.metadataLogin(t, b, identifier, nil, secret), false)
	resp := tokenRequest(t, url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {a.redirectURI},
		"client_id": {a.clientID}, "code_verifier": {a.verifier}, "resource": a.resources})
	require.Equal(t, 200, resp.status, "토큰 응답: %s", resp.body)
	var got tokens
	require.NoError(t, json.Unmarshal([]byte(resp.body), &got))
	require.NotEmpty(t, got.RefreshToken, "토큰 응답: %s", resp.body)
	return got.RefreshToken
}

// refreshed는 clientID의 리프레시 토큰 token으로 갱신한 응답과, 받았으면 새 리프레시 토큰이다.
func refreshed(t *testing.T, clientID, token string) (reply, string) {
	t.Helper()
	resp := tokenRequest(t, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {token}, "client_id": {clientID}})
	var got tokens
	_ = json.Unmarshal([]byte(resp.body), &got)
	return resp, got.RefreshToken
}

func TestEnvoyWithFeaturesHydraClientIDMetadataApprovals(t *testing.T) {
	c := newMetadataClient(t, "approvals.example.com", metadataCallback)
	startHooks(t)
	startClientIDPolicy(t, c)
	consentServer.use(metadataScreen)
	t.Cleanup(func() { consentServer.use("") })
	enrolled := func(name string) (*browser, string, string) {
		email, _ := newNamedMember(t, name)
		b := newBrowser(t)
		require.Equal(t, 200, browserLogin(t, b, "", email, nil).status)
		return b, email, enrolTOTP(t, b)
	}
	mine, myEmail, mySecret := enrolled("회원")
	other, otherEmail, otherSecret := enrolled("다른 회원")
	myToken := newMetadataAuthorization(t, c.id, metadataCallback).approvedRefreshToken(t, mine, myEmail, mySecret)
	otherToken := newMetadataAuthorization(t, c.id, metadataCallback).approvedRefreshToken(t, other, otherEmail, otherSecret)

	t.Run("승인한 URL client_id 클라이언트가 인가 화면과 같은 값과 준 scope로 목록에 있다", func(t *testing.T) {
		list := approvalsOf(t, mine).Approvals
		require.Len(t, list, 1)
		got := list[0]
		require.Equal(t, c.id, got.ClientID)
		require.Empty(t, got.ClientName)
		require.Equal(t, []string{"mcp:read", "offline_access"}, got.GrantedScope)
		require.WithinDuration(t, time.Now(), got.HandledAt, time.Minute)
		require.NotNil(t, got.Metadata)
		require.Equal(t, "approvals.example.com", got.Metadata.ClientIDHost)
		require.Equal(t, "통합 테스트 앱", got.Metadata.DeclaredName)
		require.False(t, got.Metadata.Trusted)
		require.True(t, got.Metadata.ReadGranted)
		require.False(t, got.Metadata.WriteGranted)
	})
	t.Run("다른 회원이 같은 클라이언트의 승인을 철회해도 내 승인과 리프레시 토큰은 그대로다", func(t *testing.T) {
		resp := consentAPI(t, other, "DELETE", layout.ApprovalsPath, `{"client_id":"`+c.id+`"}`)
		require.Equal(t, 204, resp.status, "철회 응답: %s", resp.body)
		require.Empty(t, approvalsOf(t, other).Approvals)
		require.Len(t, approvalsOf(t, mine).Approvals, 1)
		var again reply
		again, myToken = refreshed(t, c.id, myToken)
		require.Equal(t, 200, again.status, "갱신 응답: %s", again.body)
	})
	t.Run("철회한 다른 회원의 리프레시 토큰은 갱신되지 않는다", func(t *testing.T) {
		resp, _ := refreshed(t, c.id, otherToken)
		require.Equal(t, 400, resp.status, "갱신 응답: %s", resp.body)
		require.Contains(t, resp.body, `"invalid_grant"`)
	})
	t.Run("내 승인을 철회하면 목록이 비고 리프레시 토큰은 갱신되지 않는다", func(t *testing.T) {
		resp := consentAPI(t, mine, "DELETE", layout.ApprovalsPath, `{"client_id":"`+c.id+`"}`)
		require.Equal(t, 204, resp.status, "철회 응답: %s", resp.body)
		require.Empty(t, approvalsOf(t, mine).Approvals)
		again, _ := refreshed(t, c.id, myToken)
		require.Equal(t, 400, again.status, "갱신 응답: %s", again.body)
		require.Contains(t, again.body, `"invalid_grant"`)
	})
	t.Run("세션 없는 목록과 철회 요청은 403 consent_forbidden으로 답한다", func(t *testing.T) {
		for method, body := range map[string]string{"GET": "", "DELETE": `{"client_id":"` + c.id + `"}`} {
			resp := consentAPI(t, newBrowser(t), method, layout.ApprovalsPath, body)
			require.Equal(t, 403, resp.status, "%s 응답: %s", method, resp.body)
			require.Contains(t, resp.body, `"consent_forbidden"`)
		}
	})
}
