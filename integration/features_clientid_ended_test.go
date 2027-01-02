//go:build integration

package integration

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// startClientIDPolicyAnswering은 어느 문서 요청에나 status와 본문 body로 답하는 클라이언트 정보 리스너 자리로 policy 서비스를 띄운다.
func startClientIDPolicyAnswering(t *testing.T, status int, body string) {
	t.Helper()
	listener := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(listener.Close)
	startClientIDPolicyWith(t, listener.URL)
}

// setDocumentLastRead는 Hydra 클라이언트 id에 적힌 문서를 마지막으로 읽은 시각을 at으로 바꾼다.
func setDocumentLastRead(t *testing.T, id string, at time.Time) {
	t.Helper()
	patch, err := json.Marshal([]map[string]any{{"op": "replace", "path": "/metadata/document_last_success_at", "value": at.UTC()}})
	require.NoError(t, err)
	req, err := http.NewRequestWithContext(t.Context(), "PATCH", hydraClients+"/"+url.PathEscape(id), bytes.NewReader(patch))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	require.Equal(t, 200, resp.StatusCode)
	require.WithinDuration(t, at, documentLastRead(t, id), time.Millisecond)
}

// refreshToken은 a의 code를 토큰으로 바꿔 받은 리프레시 토큰이다.
func (a metadataAuthorization) refreshToken(t *testing.T, code string) string {
	t.Helper()
	resp := tokenRequest(t, a.tokenForm(code))
	require.Equal(t, 200, resp.status, "토큰 응답: %s", resp.body)
	var got tokens
	require.NoError(t, json.Unmarshal([]byte(resp.body), &got))
	require.NotEmpty(t, got.RefreshToken, "토큰 응답: %s", resp.body)
	return got.RefreshToken
}

// requireEnded는 clientID의 갱신 요청이 400 invalid_client로 거절되고 Hydra 클라이언트가 지워졌는지 확인한다.
func requireEnded(t *testing.T, clientID, token string) {
	t.Helper()
	resp, _ := refreshed(t, clientID, token)
	require.Equal(t, 400, resp.status, "갱신 응답: %s", resp.body)
	require.Equal(t, `{"error":"invalid_client"}`, resp.body)
	require.Equal(t, []string{"application/json"}, resp.header.Values("Content-Type"))
	require.Equal(t, []string{"no-store"}, resp.header.Values("Cache-Control"))
	_, _, ok := registeredClient(t, clientID)
	require.False(t, ok)
}

func TestEnvoyWithFeaturesHydraClientIDMetadataReplacedDocument(t *testing.T) {
	c := newMetadataClient(t, "replaced.example.com", metadataCallback)
	a := newMetadataAuthorization(t, c.id, metadataCallback)
	_, subject := newNamedMember(t, "회원")
	var old string
	var unused url.Values

	t.Run("문서를 확인한 클라이언트는 토큰을 받아 갱신한다", func(t *testing.T) {
		startClientIDPolicy(t, c)
		unused = a.tokenForm(codeOf(t, a.location(t, newBrowser(t), subject), metadataCallback))
		token := a.refreshToken(t, codeOf(t, a.location(t, newBrowser(t), subject), metadataCallback))
		var resp reply
		resp, old = refreshed(t, c.id, token)
		require.Equal(t, 200, resp.status, "갱신 응답: %s", resp.body)
		require.NotEmpty(t, old)
	})
	t.Run("문서의 client_id가 달라지면 갱신 요청을 거절하고 Hydra 클라이언트를 지운다", func(t *testing.T) {
		startClientIDPolicyAnswering(t, 200, `{"client_id":"https://other.example.com/client.json"}`)
		requireEnded(t, c.id, old)
	})
	t.Run("문서가 돌아온 뒤 다시 인가받으면 새 리프레시 토큰만 갱신된다", func(t *testing.T) {
		require.NotEmpty(t, old)
		startClientIDPolicy(t, c)
		resp, _ := refreshed(t, c.id, old)
		require.Equal(t, 401, resp.status, "갱신 응답: %s", resp.body)
		require.Contains(t, resp.body, `"invalid_client"`)

		token := a.refreshToken(t, codeOf(t, a.location(t, newBrowser(t), subject), metadataCallback))
		resp, _ = refreshed(t, c.id, old)
		require.Equal(t, 400, resp.status, "이전 토큰의 갱신 응답: %s", resp.body)
		require.Contains(t, resp.body, `"invalid_grant"`)
		resp = tokenRequest(t, unused)
		require.Equal(t, 400, resp.status, "이전 인가 코드의 토큰 응답: %s", resp.body)
		require.Contains(t, resp.body, `"invalid_grant"`)
		resp, _ = refreshed(t, c.id, token)
		require.Equal(t, 200, resp.status, "새 토큰의 갱신 응답: %s", resp.body)
	})
}

func TestEnvoyWithFeaturesHydraClientIDMetadataMissingDocument(t *testing.T) {
	c := newMetadataClient(t, "missing.example.com", metadataCallback)
	a := newMetadataAuthorization(t, c.id, metadataCallback)
	_, subject := newNamedMember(t, "회원")
	var token string
	t.Run("문서를 확인한 클라이언트는 리프레시 토큰을 받는다", func(t *testing.T) {
		startClientIDPolicy(t, c)
		token = a.refreshToken(t, codeOf(t, a.location(t, newBrowser(t), subject), metadataCallback))
	})
	for _, tc := range []struct {
		name   string
		status int
		age    time.Duration
	}{
		{"문서를 읽은 지 25시간 뒤 문서 주소가 503으로 답하면 갱신한다", 503, 25 * time.Hour},
		{"문서를 읽은 지 23시간 뒤 문서 주소가 404로 답하면 갱신한다", 404, 23 * time.Hour},
	} {
		t.Run(tc.name, func(t *testing.T) {
			require.NotEmpty(t, token)
			setDocumentLastRead(t, c.id, time.Now().Add(-tc.age))
			startClientIDPolicyAnswering(t, tc.status, "{}")
			var resp reply
			resp, token = refreshed(t, c.id, token)
			require.Equal(t, 200, resp.status, "갱신 응답: %s", resp.body)
		})
	}
	t.Run("문서를 읽은 지 25시간 뒤 문서 주소가 404로 답하면 갱신 요청을 거절하고 Hydra 클라이언트를 지운다", func(t *testing.T) {
		require.NotEmpty(t, token)
		setDocumentLastRead(t, c.id, time.Now().Add(-25*time.Hour))
		startClientIDPolicyAnswering(t, 404, "{}")
		requireEnded(t, c.id, token)
	})
}
