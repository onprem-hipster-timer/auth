package consent_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/consent"
)

func TestRefreshUnavailable(t *testing.T) {
	for _, status := range []int{400, 401, 500, 503} {
		t.Run("Kratos가 "+http.StatusText(status)+"로 답하면 502로 응답한다", func(t *testing.T) {
			server := httptest.NewServer(&fakeKratos{status: status})
			t.Cleanup(server.Close)
			resp := request(t, "POST", newRefreshService(t, server.URL), hydraHeader, hookBody("identity-1"))
			require.Equal(t, 502, resp.status, "응답 %+v", resp)
			require.Equal(t, unavailableJSON, resp.body)
		})
	}
	t.Run("Kratos가 JSON이 아닌 본문으로 답하면 502로 응답한다", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = io.WriteString(w, "<html>")
		}))
		t.Cleanup(server.Close)
		resp := request(t, "POST", newRefreshService(t, server.URL), hydraHeader, hookBody("identity-1"))
		require.Equal(t, 502, resp.status, "응답 %+v", resp)
	})
	for name, body := range map[string]string{
		"traits가 문자열인 identity":  `{"id":"identity-1","schema_id":"default","state":"active","traits":"me@example.com"}`,
		"schema_id가 수인 identity": `{"id":"identity-1","schema_id":1,"state":"active","traits":{}}`,
	} {
		t.Run("Kratos가 "+name+"로 답하면 502로 응답한다", func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_, _ = io.WriteString(w, body)
			}))
			t.Cleanup(server.Close)
			resp := request(t, "POST", newRefreshService(t, server.URL), hydraHeader, hookBody("identity-1"))
			require.Equal(t, 502, resp.status, "응답 %+v", resp)
			require.Equal(t, unavailableJSON, resp.body)
		})
	}
	t.Run("Kratos에 연결할 수 없으면 502로 응답한다", func(t *testing.T) {
		server := httptest.NewServer(&fakeKratos{})
		server.Close()
		resp := request(t, "POST", newRefreshService(t, server.URL), hydraHeader, hookBody("identity-1"))
		require.Equal(t, 502, resp.status, "응답 %+v", resp)
		require.Equal(t, unavailableJSON, resp.body)
	})
	t.Run("Kratos가 RefreshTimeout 안에 답하지 않으면 그 시간에 502로 응답한다", func(t *testing.T) {
		server := httptest.NewServer(&fakeKratos{delay: consent.RefreshTimeout + 2*time.Second,
			identities: map[string]string{"identity-1": identityJSON}})
		t.Cleanup(server.Close)
		start := time.Now()
		resp := request(t, "POST", newRefreshService(t, server.URL), hydraHeader, hookBody("identity-1"))
		elapsed := time.Since(start)
		require.Equal(t, 502, resp.status, "응답 %+v", resp)
		require.GreaterOrEqual(t, elapsed, consent.RefreshTimeout, "걸린 시간")
		require.LessOrEqual(t, elapsed, consent.RefreshTimeout+time.Second, "걸린 시간")
	})
}

func TestRefreshInvalidRequest(t *testing.T) {
	cases := []struct {
		name, method, contentType, body string
		status                          int
	}{
		{"GET 요청은 405로 응답한다", "GET", "application/json", "", 405},
		{"JSON이 아닌 본문은 400으로 응답한다", "POST", "application/json", "{", 400},
		{"subject가 없는 본문은 400으로 응답한다", "POST", "application/json", `{"session":{}}`, 400},
		{"subject가 빈 본문은 400으로 응답한다", "POST", "application/json", `{"subject":""}`, 400},
		{"Content-Type이 JSON이 아니면 400으로 응답한다", "POST", "text/plain", hookBody("identity-1"), 400},
		{"64 KiB를 넘는 본문은 400으로 응답한다", "POST", "application/json",
			`{"subject":"identity-1","pad":"` + strings.Repeat("a", 1<<16) + `"}`, 400},
	}
	for _, c := range cases {
		t.Run(c.name+"(Kratos를 호출하지 않는다)", func(t *testing.T) {
			kratos := &fakeKratos{identities: map[string]string{"identity-1": identityJSON}}
			server := httptest.NewServer(kratos)
			t.Cleanup(server.Close)
			resp := request(t, c.method, newRefreshService(t, server.URL), http.Header{"Content-Type": {c.contentType}}, c.body)
			require.Equal(t, c.status, resp.status, "응답 %+v", resp)
			require.Empty(t, kratos.taken())
		})
	}
}
