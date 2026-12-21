package hooktoken

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNew(t *testing.T) {
	t.Run("만들 때는 Hydra를 호출하지 않는다", func(t *testing.T) {
		h := newFakeHydra(600)
		newTokens(t, h)
		time.Sleep(100 * time.Millisecond)
		require.Empty(t, h.take())
	})
	for name, file := range map[string]string{
		"빈 파일": "", "목록이 아닌 파일": testClient, "클라이언트가 둘인 목록": "[" + testClient + "," + testClient + "]",
		"비밀 값이 없는 클라이언트":     `[{"client_id":"kratos-hook","audience":["a"]}]`,
		"audience가 둘인 클라이언트": `[{"client_id":"kratos-hook","client_secret":"s","audience":["a","b"]}]`,
	} {
		t.Run(name+"은 비밀 값을 담지 않은 오류다", func(t *testing.T) {
			_, err := New([]byte(file), LocalHydra())
			require.Error(t, err)
			require.NotContains(t, err.Error(), testSecret)
		})
	}
}

func TestTokenFirst(t *testing.T) {
	h := newFakeHydra(600)
	tokens, _ := newTokens(t, h)
	token, err := tokens.Token(t.Context())
	require.NoError(t, err)

	t.Run("처음 토큰을 물으면 같은 id의 클라이언트를 지우고 파일의 클라이언트를 만든 뒤 토큰을 받는다", func(t *testing.T) {
		require.Equal(t, "tok-1", token)
		require.Equal(t, []string{deleteCall, createCall, tokenCall}, h.take())
		require.Equal(t, []string{testClient}, h.created)
	})
	t.Run("토큰은 client_secret_post로 client_id, client_secret, audience를 폼으로 보내 받는다", func(t *testing.T) {
		require.Len(t, h.forms, 1)
		form := h.forms[0]
		require.Equal(t, "client_credentials", form.Get("grant_type"))
		require.Equal(t, "kratos-hook", form.Get("client_id"))
		require.Equal(t, testSecret, form.Get("client_secret"))
		require.Equal(t, "app-kratos-hook", form.Get("audience"))
		require.Empty(t, form.Get("scope"))
		require.False(t, h.basic[0], "Basic 인증 헤더")
	})
}

func TestTokenReuse(t *testing.T) {
	for _, c := range []struct {
		name      string
		expiresIn int
		reuseFor  time.Duration
	}{
		{"유효 시간이 10분이면 만료 30초 전까지", 600, 570 * time.Second},
		{"유효 시간이 1분보다 짧으면 절반이 지날 때까지", 6, 3 * time.Second},
	} {
		h := newFakeHydra(c.expiresIn)
		tokens, clock := newTokens(t, h)
		first, err := tokens.Token(t.Context())
		require.NoError(t, err)
		h.take()
		t.Run(c.name+" Hydra를 다시 호출하지 않고 같은 토큰을 준다", func(t *testing.T) {
			clock.advance(c.reuseFor - time.Millisecond)
			token, err := tokens.Token(t.Context())
			require.NoError(t, err)
			require.Equal(t, first, token)
			require.Empty(t, h.take())
		})
		t.Run(c.name+"가 지나면 클라이언트를 다시 등록하지 않고 새 토큰을 받아 그 토큰을 다시 쓴다", func(t *testing.T) {
			clock.advance(time.Millisecond)
			token, err := tokens.Token(t.Context())
			require.NoError(t, err)
			require.Equal(t, "tok-2", token)
			again, err := tokens.Token(t.Context())
			require.NoError(t, err)
			require.Equal(t, "tok-2", again)
			require.Equal(t, []string{tokenCall}, h.take())
		})
	}
}

func TestTokenConcurrent(t *testing.T) {
	h := newFakeHydra(600)
	h.gate = make(chan struct{})
	tokens, _ := newTokens(t, h)
	const callers = 20
	got := make([]string, callers)
	errs := make([]error, callers)
	var wg sync.WaitGroup
	for i := range callers {
		wg.Go(func() { got[i], errs[i] = tokens.Token(t.Context()) })
	}
	<-h.tokenArrived
	time.Sleep(100 * time.Millisecond)
	close(h.gate)
	wg.Wait()

	t.Run("토큰이 없을 때 동시에 온 호출은 Hydra의 토큰 하나를 함께 받는다", func(t *testing.T) {
		for i := range callers {
			require.NoError(t, errs[i])
			require.Equal(t, "tok-1", got[i])
		}
		require.Equal(t, []string{deleteCall, createCall, tokenCall}, h.take())
	})
}

func TestTokenWaitCanceled(t *testing.T) {
	h := newFakeHydra(600)
	h.gate = make(chan struct{})
	tokens, _ := newTokens(t, h)
	first := make(chan error, 1)
	go func() {
		_, err := tokens.Token(t.Context())
		first <- err
	}()
	<-h.tokenArrived

	t.Run("앞선 호출이 토큰을 받는 동안 ctx가 끝나면 기다리지 않고 ctx의 오류를 반환한다", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
		defer cancel()
		_, err := tokens.Token(ctx)
		require.ErrorIs(t, err, context.DeadlineExceeded)
	})
	close(h.gate)
	require.NoError(t, <-first)
	assert.Equal(t, []string{deleteCall, createCall, tokenCall}, h.take())
}
