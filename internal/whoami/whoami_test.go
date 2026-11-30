package whoami

import (
	"net/http"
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
