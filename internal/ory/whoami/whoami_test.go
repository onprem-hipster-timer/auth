package whoami

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestNew(t *testing.T) {
	t.Run("whoami는 연결 3초·응답 헤더 15초, 합쳐 18초까지 기다린다", func(t *testing.T) {
		lookup := New("http://127.0.0.1:4433")
		transport := lookup.client.Transport.(*http.Transport)
		require.Equal(t, 18*time.Second, lookup.client.Timeout)
		require.Equal(t, 15*time.Second, transport.ResponseHeaderTimeout)
		require.Equal(t, "http://127.0.0.1:4433/sessions/whoami", lookup.url)
	})
}

func TestSession(t *testing.T) {
	cases := []struct {
		name, body string
		status     int
		found      bool
		id         string
	}{
		{"200 세션 본문이면 세션의 identity id를 돌려준다", `{"id":"s","identity":{"id":"identity-1","schema_id":"default"},"x":1}`, 200, true, "identity-1"},
		{"401이면 세션이 없다", `{"error":{"id":"session_inactive"}}`, 401, false, ""},
		{"200이어도 JSON이 아니면 세션이 없다", `<html>`, 200, false, ""},
		{"200이어도 배열이면 세션이 없다", `[]`, 200, false, ""},
		{"200이어도 identity.id가 문자열이 아니면 세션이 없다", `{"identity":{"id":1}}`, 200, false, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			kratos := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(c.status)
				_, _ = io.WriteString(w, c.body)
			}))
			t.Cleanup(kratos.Close)
			lookup := New(kratos.URL)
			session, err := lookup.Session(t.Context(), "st", "")
			require.NoError(t, err)
			require.Equal(t, c.found, session != nil)
			id, err := lookup.IdentityID(t.Context(), "st", "")
			require.NoError(t, err)
			require.Equal(t, c.id, id)
		})
	}
}
