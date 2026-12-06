package clientid_test

import (
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/onprem-hipster-timer/auth/internal/clientid"
)

// waitOrDone은 d가 지나거나 요청이 끝날 때까지 기다린다.
func waitOrDone(r *http.Request, d time.Duration) {
	select {
	case <-time.After(d):
	case <-r.Context().Done():
	}
}

func TestFetchTimeouts(t *testing.T) {
	t.Run("응답 헤더가 3초 안에 오지 않으면 다시 시도할 수 있는 연결 오류다", func(t *testing.T) {
		t.Parallel()
		start := time.Now()
		_, _, err := fetchFrom(t, func(w http.ResponseWriter, r *http.Request) {
			waitOrDone(r, clientid.ResponseHeaderTimeout+time.Second)
			jsonHandler(docBody)(w, r)
		})
		requireFailure(t, err, clientid.ReasonUnreachable, true)
		elapsed := time.Since(start)
		assert.GreaterOrEqual(t, elapsed, clientid.ResponseHeaderTimeout)
		assert.Less(t, elapsed, clientid.FetchTimeout)
	})
	t.Run("본문이 가져오기 시작부터 5초 안에 끝나지 않으면 다시 시도할 수 있는 연결 오류다", func(t *testing.T) {
		t.Parallel()
		start := time.Now()
		_, _, err := fetchFrom(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"a":`)
			w.(http.Flusher).Flush()
			waitOrDone(r, clientid.FetchTimeout+time.Second)
			_, _ = io.WriteString(w, `1}`)
		})
		requireFailure(t, err, clientid.ReasonUnreachable, true)
		elapsed := time.Since(start)
		assert.GreaterOrEqual(t, elapsed, clientid.FetchTimeout)
		assert.Less(t, elapsed, clientid.FetchTimeout+time.Second)
	})
	t.Run("응답 헤더가 16 KiB를 넘으면 다시 시도할 수 있는 연결 오류다", func(t *testing.T) {
		t.Parallel()
		_, _, err := fetchFrom(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("X-Padding", strings.Repeat("a", clientid.MaxResponseHeaderBytes))
			jsonHandler(docBody)(w, r)
		})
		requireFailure(t, err, clientid.ReasonUnreachable, true)
	})
	t.Run("응답 헤더가 16 KiB보다 조금 작으면 받는다", func(t *testing.T) {
		t.Parallel()
		_, _, err := fetchFrom(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("X-Padding", strings.Repeat("a", clientid.MaxResponseHeaderBytes-1024))
			jsonHandler(docBody)(w, r)
		})
		assert.NoError(t, err)
	})
}
