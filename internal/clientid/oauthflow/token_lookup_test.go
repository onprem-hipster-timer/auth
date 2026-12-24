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
		wg.Go(func() { e.service.TokenBody(t.Context(), []byte(refreshBody())) })
	}
	wg.Wait()
}

func TestTokenBodyConcurrentLookup(t *testing.T) {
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
		assert.Equal(t, []string{"GET " + docURL, "GET " + docURL}, e.hydra.took(), "owner를 확인할 때와 맞출 때 한 번씩")
	})
	t.Run("토큰 요청이 Hydra의 답을 기다리는 동안 온 인가 요청은 따로 Hydra에 묻고 클라이언트를 만든다", func(t *testing.T) {
		e := newKeyEnv(t)
		e.hydra.arrived, e.hydra.hold = make(chan struct{}, 3), make(chan struct{})
		release := sync.OnceFunc(func() { close(e.hydra.hold) })
		t.Cleanup(release)
		var wg sync.WaitGroup
		wg.Go(func() { e.service.TokenBody(t.Context(), []byte(refreshBody())) })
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

func TestTokenBodyRepeatedLookup(t *testing.T) {
	for name, prepare := range map[string]func(*hydraAdmin){
		"Hydra에 없는 클라이언트":       func(*hydraAdmin) {},
		"owner가 다른 클라이언트":       func(h *hydraAdmin) { h.clients[docURL] = map[string]any{"client_id": docURL, "owner": "operator"} },
		"Hydra가 500으로 답한 클라이언트": func(h *hydraAdmin) { h.failWith = 500 },
	} {
		t.Run(name+"의 토큰 요청이 이어지면 Hydra에 한 번만 묻고 본문을 그대로 넘긴다", func(t *testing.T) {
			e := newKeyEnv(t)
			prepare(e.hydra)
			for range 3 {
				assert.Equal(t, refreshBody(), string(e.service.TokenBody(t.Context(), []byte(refreshBody()))))
			}
			assert.Equal(t, []string{"GET " + docURL}, e.hydra.took())
			assert.Zero(t, e.doc.count())
		})
	}
	t.Run("Hydra에 없는 클라이언트의 토큰 요청 뒤에 온 인가 요청은 바로 문서를 가져와 클라이언트를 만든다", func(t *testing.T) {
		e := newKeyEnv(t)
		e.service.TokenBody(t.Context(), []byte(refreshBody()))
		_, err := e.service.Authorize(t.Context(), keyPath)
		require.NoError(t, err)
		assert.NotNil(t, e.hydra.stored())
	})
	t.Run("문서 주소의 모양이 아닌 client_id의 토큰 요청은 Hydra에 묻지 않고 본문을 그대로 넘긴다", func(t *testing.T) {
		e := newKeyEnv(t)
		for _, id := range []string{"https://client.example.com", docURL + "?a=1", docURL + strings.Repeat("a", 2048)} {
			body := url.Values{"client_id": {id}}.Encode()
			assert.Equal(t, body, string(e.service.TokenBody(t.Context(), []byte(body))))
		}
		assert.Empty(t, e.hydra.took())
	})
}
