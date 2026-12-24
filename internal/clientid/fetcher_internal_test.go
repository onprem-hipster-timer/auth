package clientid

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// offline은 요청을 보내면 테스트를 실패시키는 Fetcher다.
func offline(t *testing.T) *Fetcher {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("요청을 보냄") }))
	t.Cleanup(s.Close)
	return New(Options{Listener: s.URL})
}

func TestFetchInvalidURLWithoutNetwork(t *testing.T) {
	invalid := []string{
		"http://client.example.com/oauth/client.json", "https://127.0.0.1/oauth/client.json",
		"https://[::1]/oauth/client.json", "https://2130706433/oauth/client.json", "https://client.example.com:443/c",
		"https://client.example.com/", "https://client.example.com/c?x", "https://app.localhost/c", "client-1",
	}
	for _, clientID := range invalid {
		t.Run(clientID+"는 요청 없이 주소 모양 오류다", func(t *testing.T) {
			_, err := offline(t).Fetch(t.Context(), clientID)
			var failure *Error
			require.ErrorAs(t, err, &failure)
			assert.Equal(t, ReasonInvalidURL, failure.Reason)
			assert.False(t, failure.Transient)
			assert.Error(t, failure.Unwrap())
		})
	}
}

func TestFetchWaitsForSlot(t *testing.T) {
	t.Parallel()
	t.Run("요청할 자리가 5초 안에 나지 않으면 요청 없이 다시 시도할 수 있는 연결 오류다", func(t *testing.T) {
		f := offline(t)
		for range MaxConcurrentFetches {
			f.slots <- struct{}{}
		}
		start := time.Now()
		_, err := f.Fetch(context.Background(), "https://client.example.com/oauth/client.json")
		var failure *Error
		require.ErrorAs(t, err, &failure)
		assert.Equal(t, ReasonUnreachable, failure.Reason)
		assert.True(t, failure.Transient)
		assert.ErrorIs(t, err, context.DeadlineExceeded)
		assert.GreaterOrEqual(t, time.Since(start), FetchTimeout)
	})
}
