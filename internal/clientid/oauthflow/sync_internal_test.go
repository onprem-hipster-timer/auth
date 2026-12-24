package oauthflow

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/clientid/clientconfig"
	"github.com/onprem-hipster-timer/auth/internal/clientid/clientidtest"
	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

func TestCacheAge(t *testing.T) {
	for _, tc := range []struct {
		name         string
		maxAge, want time.Duration
	}{
		{"max-age가 없는 문서(0)는 하한만큼 쓴다", 0, MinCacheAge},
		{"하한보다 짧은 max-age는 하한만큼 쓴다", 30 * time.Second, MinCacheAge},
		{"하한과 상한 사이의 max-age는 그대로 쓴다", 5 * time.Minute, 5 * time.Minute},
		{"하한과 같은 max-age는 그대로 쓴다", MinCacheAge, MinCacheAge},
		{"상한과 같은 max-age는 그대로 쓴다", MaxCacheAge, MaxCacheAge},
		{"상한보다 긴 max-age는 상한만큼 쓴다", 24 * time.Hour, MaxCacheAge},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, cacheAge(tc.maxAge))
		})
	}
}

func TestLoadTimeout(t *testing.T) {
	t.Run("문서와 키로 클라이언트를 맞추는 시간은 Envoy가 policy 서비스의 답을 기다리는 시간보다 짧다", func(t *testing.T) {
		assert.Less(t, loadTimeout, layout.MessageTimeout)
	})
}

// readAge는 문서와 키 집합이 각각 docControl과 keysControl을 Cache-Control로 답할 때 read의 maxAge다.
func readAge(t *testing.T, docControl, keysControl string) time.Duration {
	t.Helper()
	const host, id = "client.example.com", "https://client.example.com/c"
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/c" {
			w.Header().Set("Cache-Control", docControl)
			_, _ = io.WriteString(w, `{"client_id":"`+id+`","redirect_uris":["https://app.example.com/cb"],`+
				`"token_endpoint_auth_method":"private_key_jwt","jwks_uri":"https://`+host+`/k"}`)
			return
		}
		w.Header().Set("Cache-Control", keysControl)
		_, _ = io.WriteString(w, `{"keys":[{"kty":"EC","crv":"P-256","use":"sig",`+
			`"x":"axfR8uEsQkf4vOblY6RA8ncDfYEt6zOg9KE5RdiYwpY","y":"T-NC4v4af5uO5-tKfA-eFivOM1drMV7Oy7ZAaDe_UfU"}]}`)
	}))
	t.Cleanup(server.Close)
	hydra := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(hydra.Close)
	service := New(clientidtest.Options(t, server, host), hydra.URL, clientconfig.Default())
	_, maxAge, err := service.read(t.Context(), id)
	require.NoError(t, err)
	return maxAge
}

func TestReadMaxAge(t *testing.T) {
	for _, tc := range []struct {
		name, doc, keys string
		want            time.Duration
	}{
		{"키 집합의 max-age가 더 짧으면 키 집합의 것이다", "max-age=500", "max-age=120", 2 * time.Minute},
		{"문서의 max-age가 더 짧으면 문서의 것이다", "max-age=120", "max-age=500", 2 * time.Minute},
		{"키 집합에 no-store가 있으면 0이다", "max-age=500", "no-store", 0},
	} {
		t.Run("다시 쓰는 시간은 "+tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, readAge(t, tc.doc, tc.keys))
		})
	}
}
