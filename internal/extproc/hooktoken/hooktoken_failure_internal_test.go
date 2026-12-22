package hooktoken

import (
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestTokenHydraFailure(t *testing.T) {
	h := newFakeHydra(600)
	tokens, _ := newTokens(t, h)

	t.Run("훅 클라이언트를 등록하지 못하면 토큰을 요청하지 않고 오류다", func(t *testing.T) {
		h.set(func(h *fakeHydra) { h.adminStatus = http.StatusServiceUnavailable })
		_, err := tokens.Token(t.Context())
		require.Error(t, err)
		require.Equal(t, []string{deleteCall}, h.take())
	})
	t.Run("다음 호출은 다시 등록한다", func(t *testing.T) {
		h.set(func(h *fakeHydra) { h.adminStatus, h.tokenStatus = 0, http.StatusServiceUnavailable })
		_, err := tokens.Token(t.Context())
		require.Error(t, err)
		require.Equal(t, []string{deleteCall, createCall, tokenCall}, h.take())
	})
	t.Run("Hydra가 토큰을 주지 않으면 오류이고 다음 호출은 등록하지 않고 토큰만 다시 요청한다", func(t *testing.T) {
		h.set(func(h *fakeHydra) { h.tokenStatus = 0 })
		token, err := tokens.Token(t.Context())
		require.NoError(t, err)
		require.Equal(t, "tok-1", token)
		require.Equal(t, []string{tokenCall}, h.take())
	})
	t.Run("토큰 응답에 access_token이 없으면 오류다", func(t *testing.T) {
		empty := newFakeHydra(600)
		other, _ := newTokens(t, empty)
		empty.set(func(h *fakeHydra) { h.tokenStatus = http.StatusOK })
		_, err := other.Token(t.Context())
		require.Error(t, err)
	})
}

func TestTokenInvalidClient(t *testing.T) {
	t.Run("등록해 둔 클라이언트를 Hydra가 모르면 한 번 다시 등록하고 받은 토큰을 준다", func(t *testing.T) {
		h := newFakeHydra(600)
		tokens, clock := newTokens(t, h)
		_, err := tokens.Token(t.Context())
		require.NoError(t, err)
		h.take()
		h.set(func(h *fakeHydra) { h.known = "" })
		clock.advance(time.Hour)
		token, err := tokens.Token(t.Context())
		require.NoError(t, err)
		require.Equal(t, "tok-2", token)
		require.Equal(t, []string{tokenCall, deleteCall, createCall, tokenCall}, h.take())
	})
	t.Run("다시 등록해도 Hydra가 클라이언트를 인증하지 못하면 다시 등록은 한 번만 하고 오류다", func(t *testing.T) {
		h := newFakeHydra(600)
		tokens, clock := newTokens(t, h)
		_, err := tokens.Token(t.Context())
		require.NoError(t, err)
		h.take()
		h.set(func(h *fakeHydra) { h.rejectClient = true })
		clock.advance(time.Hour)
		_, err = tokens.Token(t.Context())
		require.ErrorIs(t, err, errInvalidClient)
		require.Equal(t, []string{tokenCall, deleteCall, createCall, tokenCall}, h.take())
	})
	t.Run("처음 등록한 직후에 Hydra가 클라이언트를 인증하지 못하면 다시 등록하지 않고 오류다", func(t *testing.T) {
		h := newFakeHydra(600)
		h.rejectClient = true
		tokens, _ := newTokens(t, h)
		_, err := tokens.Token(t.Context())
		require.ErrorIs(t, err, errInvalidClient)
		require.Equal(t, []string{deleteCall, createCall, tokenCall}, h.take())
	})
}
