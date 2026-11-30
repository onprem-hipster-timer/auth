//go:build integration

package integration

import (
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// adminAccess는 관리 경로 하나다. base는 요청할 주소, header는 요청마다 붙이는 헤더다.
type adminAccess struct {
	name, base string
	header     http.Header
}

// adminURL은 관리 리스너의 주소다.
var adminURL = "http://127.0.0.1:" + strconv.Itoa(layout.AdminListenPort)

// do는 a로 method path 요청을 보낸다. 공개 리스너로 보내는 요청에는 send와 같이 ORIGIN_HEADER_NAME 헤더를 붙인다.
func (a adminAccess) do(t *testing.T, method, path, body string) reply {
	t.Helper()
	header := a.header.Clone()
	if body != "" {
		header.Set("Content-Type", "application/json")
	}
	if a.base == envoyURL {
		return send(t, method, path, header, body)
	}
	req, err := http.NewRequestWithContext(t.Context(), method, a.base+path, strings.NewReader(body))
	require.NoError(t, err)
	req.Header = header
	resp, err := client.Do(req)
	if err != nil {
		return reply{err: err}
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(resp.Body)
	return reply{resp.StatusCode, resp.Header.Get("Content-Type"), string(data), resp.Header, err}
}

// createGuest는 a로 참조 애플리케이션과 같은 본문의 게스트 identity를 만들고 그 id를 반환한다.
func (a adminAccess) createGuest(t *testing.T, handle string) string {
	t.Helper()
	body, _ := json.Marshal(map[string]any{
		"schema_id":            "guest",
		"traits":               map[string]any{"handle": handle, "name": "관리"},
		"state":                "active",
		"credentials":          map[string]any{"password": map[string]any{"config": map[string]any{"password": password}}},
		"verifiable_addresses": []any{map[string]any{"value": handle, "via": "email", "verified": true, "status": "completed"}},
	})
	resp := a.do(t, "POST", "/identity/admin/identities", string(body))
	var identity struct{ ID string }
	require.NoError(t, resp.err, "생성 응답: %+v", resp)
	require.Equal(t, 201, resp.status, "생성 응답: %+v", resp)
	require.NoError(t, json.Unmarshal([]byte(resp.body), &identity), "생성 응답: %+v", resp)
	require.NotEmpty(t, identity.ID, "생성 응답: %+v", resp)
	return identity.ID
}

// identityStatus는 Kratos 관리 API에 직접 요청한 identity 조회의 응답 상태다.
func identityStatus(t *testing.T, id string) int {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), "GET", kratosAdmin+"/admin/identities/"+id+"?include_credential=password", nil)
	require.NoError(t, err)
	resp, err := client.Do(req)
	require.NoError(t, err)
	_ = resp.Body.Close()
	return resp.StatusCode
}

// nextLink는 Link 헤더의 rel="next" 주소다.
func nextLink(header http.Header) string {
	m := regexp.MustCompile(`<([^>]*)>;\s*rel="next"`).FindStringSubmatch(header.Get("Link"))
	if m == nil {
		return ""
	}
	return m[1]
}

func uniqueHandle(prefix string) string {
	return prefix + "-" + strconv.FormatInt(time.Now().UnixNano(), 36) + "@guest.invalid"
}

// revoked는 resp가 세션 만료 요청에 Kratos가 한 응답인지 답한다. Kratos는 세션이 없는 identity에는 본문이 있는 404로 응답한다.
func revoked(resp reply) bool {
	return resp.err == nil && (resp.status == 204 || resp.status == 404 && strings.Contains(resp.body, "Unable to locate the resource"))
}

// bearer는 token을 담은 Authorization 헤더다.
func bearer(token string) http.Header {
	return http.Header{"Authorization": {"Bearer " + token}}
}

// waitForJWKS는 Envoy가 발급자의 JWKS를 받아 token으로 관리 경로를 호출할 수 있을 때까지 기다린다.
func waitForJWKS(t *testing.T, token string) {
	t.Helper()
	for deadline := time.Now().Add(30 * time.Second); time.Now().Before(deadline); time.Sleep(500 * time.Millisecond) {
		if resp := send(t, "GET", "/identity/admin/identities?page_size=1", bearer(token), ""); resp.status == 200 {
			return
		}
	}
	require.Fail(t, "Envoy가 JWKS를 받지 못함")
}
