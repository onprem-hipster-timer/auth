//go:build integration

package integration

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

const metadataCallback = "https://app.example.com/callback"

// clientIDRefused는 policy 서비스가 client_id 주소의 문서로 확인하지 못한 인가 요청에 status로 답하는 본문이다.
func clientIDRefused(status int) string {
	return `{"error":{"id":"invalid_client","code":` + strconv.Itoa(status) + `,"status":"` + http.StatusText(status) +
		`","reason":"클라이언트를 확인할 수 없습니다."}}`
}

// requireHydraError는 resp가 Hydra의 오류 화면으로 보내는 302 응답이고, 오류가 invalid_request이며 까닭에 hint가 있는지 검사한다.
func requireHydraError(t *testing.T, resp reply, hint string) {
	t.Helper()
	location := resp.header.Get("Location")
	require.Equal(t, 302, resp.status, "응답 %+v", resp)
	require.True(t, strings.HasPrefix(location, envoyURL+"/oauth2/fallbacks/error?"), "Location %q", location)
	require.Equal(t, "invalid_request", locationQuery(t, location).Get("error"), "Location %q", location)
	require.Contains(t, locationQuery(t, location).Get("error_description"), hint)
}

// exchangeAndRefresh는 a의 인가 응답 code를 a.redirectURI로 토큰으로 바꾸고, 받은 리프레시 토큰으로 다시 토큰을 받는다.
func (a metadataAuthorization) exchangeAndRefresh(t *testing.T, code string) {
	t.Helper()
	resp := tokenRequest(t, a.tokenForm(code))
	require.Equal(t, 200, resp.status, "토큰 응답: %s", resp.body)
	var got tokens
	require.NoError(t, json.Unmarshal([]byte(resp.body), &got))
	require.NotEmpty(t, got.AccessToken, "토큰 응답: %s", resp.body)
	require.NotEmpty(t, got.RefreshToken, "토큰 응답: %s", resp.body)
	refreshed := tokenRequest(t, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {got.RefreshToken},
		"client_id": {a.clientID}})
	require.Equal(t, 200, refreshed.status, "갱신 응답: %s", refreshed.body)
}

func TestEnvoyWithFeaturesHydraClientIDMetadata(t *testing.T) {
	c := newMetadataClient(t, "mcp.example.com", metadataCallback, "http://localhost:3118/callback")
	startClientIDPolicy(t, c)
	_, subject := newNamedMember(t, "회원")

	t.Run("discovery 문서에 client_id_metadata_document_supported가 true로 있다", func(t *testing.T) {
		resp := send(t, "GET", "/.well-known/oauth-authorization-server", http.Header{}, "")
		require.Equal(t, 200, resp.status, "응답: %s", resp.body)
		var doc map[string]any
		require.NoError(t, json.Unmarshal([]byte(resp.body), &doc))
		require.Equal(t, true, doc["client_id_metadata_document_supported"])
	})
	t.Run("문서의 https redirect URI로 인가 코드를 받아 토큰으로 바꾸고 갱신한다", func(t *testing.T) {
		a := newMetadataAuthorization(t, c.id, metadataCallback)
		a.exchangeAndRefresh(t, codeOf(t, a.location(t, newBrowser(t), subject), metadataCallback))
	})
	t.Run("문서에 없는 redirect URI의 인가 요청은 Hydra가 redirect URI 대신 자신의 오류 화면으로 보낸다", func(t *testing.T) {
		a := newMetadataAuthorization(t, c.id, "https://app.example.com/other")
		requireHydraError(t, newBrowser(t).do(t, "GET", a.url(), nil, ""), "redirect_uri")
	})
	t.Run("이름을 풀 수 없는 문서 주소의 인가 요청은 503 invalid_client로 답한다", func(t *testing.T) {
		id := "https://unknown.example.com/oauth/client.json"
		resp := newBrowser(t).do(t, "GET", newMetadataAuthorization(t, id, metadataCallback).url(), nil, "")
		require.Equal(t, 503, resp.status, "응답: %s", resp.body)
		require.Equal(t, clientIDRefused(503), resp.body)
		require.Empty(t, resp.header.Get("Location"))
	})
	t.Run("resource와 같은 client_id의 인가 요청은 문서를 가져오지 않고 400 invalid_client로 답한다", func(t *testing.T) {
		before := c.requests.Load()
		resp := newBrowser(t).do(t, "GET", newMetadataAuthorization(t, mcpResource, metadataCallback).url(), nil, "")
		require.Equal(t, 400, resp.status, "응답: %s", resp.body)
		require.Equal(t, clientIDRefused(400), resp.body)
		require.Equal(t, before, c.requests.Load())
	})
	t.Run("404로 답하는 문서 주소의 인가 요청은 400 invalid_client로 답한다", func(t *testing.T) {
		id := "https://" + c.host + "/missing.json"
		resp := newBrowser(t).do(t, "GET", newMetadataAuthorization(t, id, metadataCallback).url(), nil, "")
		require.Equal(t, 400, resp.status, "응답: %s", resp.body)
		require.Equal(t, clientIDRefused(400), resp.body)
	})
}

func TestEnvoyWithFeaturesHydraClientIDMetadataAddressLimit(t *testing.T) {
	c := newMetadataClient(t, "limit.example.com", metadataCallback)
	startClientIDPolicy(t, c)

	t.Run("같은 주소의 인가 요청은 60번 남짓 policy 서비스와 Hydra에 닿은 뒤 Envoy가 429로 답한다", func(t *testing.T) {
		path := "/oauth2/auth?" + url.Values{"client_id": {"registered-client"}, "response_type": {"code"}}.Encode()
		header := http.Header{"X-Forwarded-For": {"203.0.113.91"}}
		passed := -1
		var last reply
		for i := range addressLimit + 10 {
			last = send(t, "GET", path, header, "")
			require.NoError(t, last.err)
			if last.status == 429 {
				passed = i
				break
			}
		}
		require.GreaterOrEqual(t, passed, addressLimit, "429 전에 넘긴 요청")
		require.LessOrEqual(t, passed, addressLimit+5, "429 전에 넘긴 요청")
		requireRateLimited(t, last)
		other := send(t, "GET", path, http.Header{"X-Forwarded-For": {"203.0.113.92"}}, "")
		require.NotEqual(t, 429, other.status, "다른 주소의 응답: %+v", other)
	})
}
