package whoami

import (
	"net/http"
	"testing"
	"time"
)

func TestNew(t *testing.T) {
	t.Run("whoami는 연결 3초·응답 헤더 15초, 합쳐 18초까지 기다린다", func(t *testing.T) {
		lookup := New("http://127.0.0.1:4433")
		transport := lookup.client.Transport.(*http.Transport)
		if lookup.client.Timeout != 18*time.Second || transport.ResponseHeaderTimeout != 15*time.Second || lookup.url != "http://127.0.0.1:4433/sessions/whoami" {
			t.Fatalf("상한: %s, %s, %s", lookup.client.Timeout, transport.ResponseHeaderTimeout, lookup.url)
		}
	})
}
