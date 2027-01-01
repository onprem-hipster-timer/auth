package oauthflow_test

import (
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// refreshTogether는 docURL 클라이언트의 갱신 요청 여덟 개를 동시에 넘긴다.
func refreshTogether(t *testing.T, e *env) {
	t.Helper()
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() { e.service.Token(t.Context(), tokenFormType, "", []byte(refreshBody())) })
	}
	wg.Wait()
}

func TestTokenConcurrentLookup(t *testing.T) {
	t.Run("Hydra에 없는 클라이언트의 토큰 요청이 동시에 오면 Hydra에 한 번만 묻는다", func(t *testing.T) {
		e := newKeyEnv(t)
		refreshTogether(t, e)
		assert.Equal(t, []string{"GET " + docURL}, e.hydra.took())
	})
	t.Run("문서로 만든 클라이언트의 토큰 요청이 동시에 오면 한 번만 묻고 한 번만 맞춘다", func(t *testing.T) {
		e := registeredEnv(t)
		fetched := e.doc.count()
		refreshTogether(t, e)
		assert.Equal(t, fetched+1, e.doc.count())
		assert.Equal(t, []string{"GET " + docURL, "GET " + docURL, "PATCH " + docURL}, e.hydra.took(), "owner를 확인할 때와 맞출 때 한 번씩")
	})
	t.Run("토큰 요청이 Hydra의 답을 기다리는 동안 온 인가 요청은 따로 Hydra에 묻고 클라이언트를 만든다", func(t *testing.T) {
		e := newKeyEnv(t)
		e.hydra.arrived, e.hydra.hold = make(chan struct{}, 3), make(chan struct{})
		release := sync.OnceFunc(func() { close(e.hydra.hold) })
		t.Cleanup(release)
		var wg sync.WaitGroup
		wg.Go(func() { e.service.Token(t.Context(), tokenFormType, "", []byte(refreshBody())) })
		<-e.hydra.arrived
		authorized := make(chan error, 1)
		go func() {
			_, err := e.service.Authorize(t.Context(), keyPath)
			authorized <- err
		}()
		select {
		case <-e.hydra.arrived:
		case <-time.After(5 * time.Second):
			require.Fail(t, "인가 요청이 Hydra에 묻지 않음")
		}
		release()
		require.NoError(t, <-authorized)
		wg.Wait()
		assert.NotNil(t, e.hydra.stored())
	})
}

func TestTokenRepeatedLookup(t *testing.T) {
	for name, prepare := range map[string]func(*hydraAdmin){
		"Hydra에 없는 클라이언트":       func(*hydraAdmin) {},
		"owner가 다른 클라이언트":       func(h *hydraAdmin) { h.clients[docURL] = map[string]any{"client_id": docURL, "owner": "operator"} },
		"Hydra가 500으로 답한 클라이언트": func(h *hydraAdmin) { h.failWith = 500 },
	} {
		t.Run(name+"의 토큰 요청이 이어지면 Hydra에 한 번만 묻는다", func(t *testing.T) {
			e := newKeyEnv(t)
			prepare(e.hydra)
			for range 3 {
				e.service.Token(t.Context(), tokenFormType, "", []byte(refreshBody()))
			}
			assert.Equal(t, []string{"GET " + docURL}, e.hydra.took())
			assert.Zero(t, e.doc.count())
		})
	}
	t.Run("Hydra에 없는 클라이언트의 토큰 요청 뒤에 온 인가 요청은 바로 문서를 가져와 클라이언트를 만든다", func(t *testing.T) {
		e := newKeyEnv(t)
		e.service.Token(t.Context(), tokenFormType, "", []byte(refreshBody()))
		_, err := e.service.Authorize(t.Context(), keyPath)
		require.NoError(t, err)
		assert.NotNil(t, e.hydra.stored())
	})
	t.Run("문서 주소의 모양이 아닌 client_id의 토큰 요청은 Hydra에 묻지 않고 본문을 그대로 넘긴다", func(t *testing.T) {
		e := newKeyEnv(t)
		for _, id := range []string{"https://client.example.com", docURL + "?a=1", docURL + strings.Repeat("a", 2048)} {
			body := url.Values{"client_id": {id}}.Encode()
			e.service.Token(t.Context(), tokenFormType, "", []byte(body))
		}
		assert.Empty(t, e.hydra.took())
	})
}

func TestTokenLocalhost(t *testing.T) {
	body := func(redirectURI string) string {
		return url.Values{"grant_type": {"authorization_code"}, "client_id": {docURL}, "redirect_uri": {redirectURI}}.Encode()
	}
	const sent = "http://localhost:49152/callback"
	want := body("http://127.0.0.1:49152/callback")
	e := newEnv(t, "http://localhost/callback", "http://localhost:3118/fixed")
	_, err := e.service.Authorize(t.Context(), authPath(sent))
	require.NoError(t, err)
	e.hydra.took()

	t.Run("문서를 기억하는 동안의 토큰 요청은 Hydra를 부르지 않고 redirect_uri를 인가 요청과 같은 표기로 바꾼다", func(t *testing.T) {
		assert.Equal(t, want, string(e.service.Token(t.Context(), tokenFormType, "", []byte(body(sent)))))
		assert.Empty(t, e.hydra.took())
	})
	t.Run("문서에 포트를 적은 localhost 주소의 토큰 요청은 바꾸지 않는다", func(t *testing.T) {
		fixed := body("http://localhost:3118/fixed")
		assert.Equal(t, fixed, string(e.service.Token(t.Context(), tokenFormType, "", []byte(fixed))))
	})
	t.Run("client_id가 https 주소가 아닌 토큰 요청은 바꾸지 않는다", func(t *testing.T) {
		other := url.Values{"client_id": {"c1"}, "redirect_uri": {sent}}.Encode()
		assert.Equal(t, other, string(e.service.Token(t.Context(), tokenFormType, "", []byte(other))))
		assert.Empty(t, e.hydra.took())
	})
	t.Run("Hydra에 없는 클라이언트의 토큰 요청은 본문을 바꾸지 않고 Hydra를 한 번만 읽는다", func(t *testing.T) {
		unknown := newEnv(t, "http://localhost/callback")
		for range 3 {
			assert.Equal(t, body(sent), string(unknown.service.Token(t.Context(), tokenFormType, "", []byte(body(sent)))))
		}
		assert.Len(t, unknown.hydra.took(), 1)
	})
}

func TestTokenLocalhostWithoutDocument(t *testing.T) {
	const (
		sent  = "http://localhost:54321/callback"
		fixed = "http://localhost:3118/callback"
		ip    = "http://127.0.0.1:54321/callback"
	)
	body := func(uri string) []byte {
		return []byte(url.Values{"grant_type": {"authorization_code"}, "client_id": {docURL}, "redirect_uri": {uri}}.Encode())
	}
	for name, first := range map[string]string{
		"인가 뒤 문서를 다시 받지 못해도 코드 교환은 인가 요청과 같은 주소로 넘긴다":     "",
		"갱신 때 문서를 받지 못한 뒤 1분 안의 코드 교환도 인가 요청과 같은 주소로 넘긴다": "refresh",
		"다른 인가 요청에서 문서를 받지 못한 뒤의 코드 교환도 등록된 주소로 넘긴다":      "authorize",
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t, "http://localhost/callback", fixed, "http://[::1]/callback")
			a, err := e.service.Authorize(t.Context(), authPath(sent))
			require.NoError(t, err)
			require.Equal(t, authPath(ip, "loopback_redirect_host", "localhost"), a.Path)
			e.hydra.took()
			e.service = restarted(t, e)
			e.doc.set(503, "", "")
			switch first {
			case "authorize":
				_, err = e.service.Authorize(t.Context(), authPath(sent))
				require.Error(t, err)
			case "refresh":
				e.service.Token(t.Context(), tokenFormType, "", []byte(refreshBody()))
			}
			assert.Equal(t, body(ip), e.service.Token(t.Context(), tokenFormType, "", body(sent)))
			for _, uri := range []string{fixed, ip, "http://[::1]:54321/callback", "http://localhost:54321/other"} {
				assert.Equal(t, body(uri), e.service.Token(t.Context(), tokenFormType, "", body(uri)), uri)
			}
			assert.Equal(t, 2, e.doc.count())
			assert.Equal(t, []string{"GET " + docURL}, e.hydra.took())
		})
	}
	t.Run("owner가 다른 클라이언트에 등록된 localhost 주소는 코드 교환에 쓰지 않는다", func(t *testing.T) {
		e := newEnv(t, "http://localhost/callback")
		e.hydra.clients[docURL] = map[string]any{"owner": "operator", "redirect_uris": []string{"http://localhost/callback"}}
		assert.Equal(t, body(sent), e.service.Token(t.Context(), tokenFormType, "", body(sent)))
		assert.Zero(t, e.doc.count())
	})
	t.Run("Hydra에 127.0.0.1 주소만 있고 문서를 받지 못하면 localhost 주소를 바꾸지 않는다", func(t *testing.T) {
		e := newEnv(t, "http://127.0.0.1/callback")
		_, err := e.service.Authorize(t.Context(), authPath(ip))
		require.NoError(t, err)
		e.doc.set(503, "", "")
		assert.Equal(t, body(sent), restarted(t, e).Token(t.Context(), tokenFormType, "", body(sent)))
	})
	t.Run("Hydra에 127.0.0.1 주소만 있어도 문서로 맞춘 직후의 코드 교환은 localhost 주소를 바꾼다", func(t *testing.T) {
		e := newEnv(t, "http://localhost/callback")
		_, err := e.service.Authorize(t.Context(), authPath(sent))
		require.NoError(t, err)
		e.hydra.stored()["redirect_uris"] = []string{"http://127.0.0.1/callback"}
		assert.Equal(t, body(ip), restarted(t, e).Token(t.Context(), tokenFormType, "", body(sent)))
		assert.Equal(t, []any{"http://localhost/callback", "http://127.0.0.1/callback"}, e.hydra.stored()["redirect_uris"])
	})
}
