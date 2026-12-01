//go:build integration

package integration

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/envvar"
)

// postChunked는 a로 길이를 모르는 JSON 본문의 POST path 요청을 보낸다. 공개 리스너로 보내는 요청에는 send와 같은 헤더를 붙인다.
func (a adminAccess) postChunked(t *testing.T, path, payload string) reply {
	t.Helper()
	header := a.header.Clone()
	header.Set("Content-Type", "application/json")
	if a.base == envoyURL {
		header = withTestAddress(t, header)
		if originHeader != "" {
			header.Set(originHeader, envvar.OriginHeaderValue.Value())
		}
	}
	req, err := http.NewRequestWithContext(t.Context(), "POST", a.base+path, io.MultiReader(strings.NewReader(payload)))
	require.NoError(t, err)
	req.Header = header
	resp, err := client.Do(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	data, _ := io.ReadAll(resp.Body)
	return reply{status: resp.StatusCode, body: string(data)}
}

// guestWithMetadata는 metadata_admin.note에 size바이트 문자열을 담은 게스트 identity 생성 본문이다.
func guestWithMetadata(handle string, size int) string {
	body, _ := json.Marshal(map[string]any{
		"schema_id":      "guest",
		"traits":         map[string]any{"handle": handle, "name": "관리"},
		"metadata_admin": map[string]any{"note": strings.Repeat("m", size)},
	})
	return string(body)
}

// testAdminBodyLimit는 a의 identity 생성 요청에 본문 상한(1 MiB)이 적용되고, 상한보다 큰 응답은 그대로 받는지 검사한다.
func testAdminBodyLimit(t *testing.T, a adminAccess) {
	t.Run(a.name+"로 보낸 2MB chunked identity 생성 요청은 Kratos에 닿지 않고 Envoy가 413으로 답한다", func(t *testing.T) {
		handle := uniqueHandle("large")
		resp := a.postChunked(t, "/identity/admin/identities", guestWithMetadata(handle, 2_000_000))
		var found []any
		getJSON(t, kratosAdmin+"/admin/identities?credentials_identifier="+handle, &found)
		require.Equal(t, 413, resp.status, "응답 %s", resp.body)
		require.Empty(t, found, "생성된 identity")
	})

	t.Run(a.name+"로 700KB 본문의 identity 두 개를 만들고 1 MiB를 넘는 목록 응답을 그대로 받는다", func(t *testing.T) {
		query := url.Values{}
		for range 2 {
			resp := a.postChunked(t, "/identity/admin/identities", guestWithMetadata(uniqueHandle("large"), 700_000))
			var created struct{ ID string }
			require.Equal(t, 201, resp.status, "생성 응답 %.200s", resp.body)
			require.NoError(t, json.Unmarshal([]byte(resp.body), &created))
			query.Add("ids", created.ID)
		}
		resp := a.do(t, "GET", "/identity/admin/identities?"+query.Encode(), "")
		var list []any
		require.Equal(t, 200, resp.status, "목록 응답 %.200s", resp.body)
		require.Greater(t, len(resp.body), 1<<20, "목록 응답 크기")
		require.NoError(t, json.Unmarshal([]byte(resp.body), &list))
		require.Len(t, list, 2)
	})
}

func TestEnvoyWithFeaturesKratosAdminBodyLimit(t *testing.T) {
	issuer := startIssuer(t)
	startKratosPolicy(t)
	startHooks(t)
	token := issuer.token(t, claims(nil))
	waitForJWKS(t, token)
	testAdminBodyLimit(t, adminAccess{name: "공개 리스너의 관리 경로", base: envoyURL, header: bearer(token)})
	testAdminBodyLimit(t, adminAccess{name: "관리 리스너", base: adminURL, header: http.Header{}})
}
