package ready_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/consent/internal/ready"
)

const timeout = 5 * time.Second

// names는 대상 이름이다.
var names = []string{"policy", "hook-client", "smokescreen", "kratos", "hydra"}

// counted는 names의 대상마다 check로 확인하고 확인한 횟수를 세는 대상이다.
func counted(check func(ctx context.Context, name string) error) ([]ready.Target, map[string]*atomic.Int64) {
	var targets []ready.Target
	calls := map[string]*atomic.Int64{}
	for _, name := range names {
		n := &atomic.Int64{}
		calls[name] = n
		targets = append(targets, ready.Target{Name: name, Check: func(ctx context.Context) error {
			n.Add(1)
			return check(ctx, name)
		}})
	}
	return targets, calls
}

// get은 h에 ctx로 GET 요청을 보낸 응답이다.
func get(ctx context.Context, h http.Handler) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequestWithContext(ctx, http.MethodGet, "/health/ready", nil))
	return w
}

func TestChecker(t *testing.T) {
	t.Run("대상이 모두 준비됐으면 200 {\"status\":\"ok\"}로 답한다", func(t *testing.T) {
		targets, _ := counted(func(context.Context, string) error { return nil })
		w := get(t.Context(), ready.New(timeout, targets))
		require.Equal(t, http.StatusOK, w.Code)
		require.Equal(t, "application/json", w.Header().Get("Content-Type"))
		require.JSONEq(t, `{"status":"ok"}`, w.Body.String())
	})
	for _, failing := range names {
		t.Run(failing+"만 준비되지 않았으면 503으로 그 대상만 적는다", func(t *testing.T) {
			targets, _ := counted(func(_ context.Context, name string) error {
				if name == failing {
					return ready.ErrNotReady
				}
				return nil
			})
			w := get(t.Context(), ready.New(timeout, targets))
			require.Equal(t, http.StatusServiceUnavailable, w.Code)
			require.Equal(t, "application/json", w.Header().Get("Content-Type"))
			require.Equal(t, `{"errors":{"`+failing+`":"준비되지 않았습니다."}}`, w.Body.String())
		})
	}
	t.Run("연결하지 못한 대상은 받은 오류의 주소와 포트 없이 정해 둔 문구로 적는다", func(t *testing.T) {
		targets, _ := counted(func(_ context.Context, name string) error {
			if name == "hydra" {
				return errors.New("dial tcp 127.0.0.1:4444: connect: connection refused")
			}
			return nil
		})
		w := get(t.Context(), ready.New(timeout, targets))
		require.Equal(t, http.StatusServiceUnavailable, w.Code)
		require.Equal(t, `{"errors":{"hydra":"연결할 수 없습니다."}}`, w.Body.String())
	})
	t.Run("확인할 때마다 대상을 다시 확인하므로 다음 요청이 회복한 대상을 200으로 본다", func(t *testing.T) {
		var down atomic.Bool
		down.Store(true)
		targets, calls := counted(func(_ context.Context, name string) error {
			if name == "kratos" && down.Load() {
				return ready.ErrNotReady
			}
			return nil
		})
		c := ready.New(timeout, targets)
		require.Equal(t, http.StatusServiceUnavailable, get(t.Context(), c).Code)
		down.Store(false)
		require.Equal(t, http.StatusOK, get(t.Context(), c).Code)
		require.Equal(t, http.StatusOK, get(t.Context(), c).Code)
		for _, name := range names {
			require.Equal(t, int64(3), calls[name].Load(), "%s를 확인한 횟수", name)
		}
	})
}

func TestCheckerTimeout(t *testing.T) {
	t.Run("제한 시간 안에 답하지 않는 대상이 있으면 제한 시간에 503으로 그 대상을 적는다", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			targets, _ := counted(func(ctx context.Context, name string) error {
				if name == "policy" {
					<-ctx.Done()
					return ctx.Err()
				}
				return nil
			})
			start := time.Now()
			w := get(t.Context(), ready.New(timeout, targets))
			require.Equal(t, timeout, time.Since(start))
			require.Equal(t, http.StatusServiceUnavailable, w.Code)
			require.Equal(t, `{"errors":{"policy":"제한 시간 안에 답하지 않았습니다."}}`, w.Body.String())
		})
	})
	t.Run("제한 시간이 지나도 돌아오지 않는 대상을 기다리지 않고 제한 시간에 답한다", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			stuck := make(chan struct{})
			defer close(stuck)
			targets, _ := counted(func(_ context.Context, name string) error {
				switch name {
				case "smokescreen":
					<-stuck
				case "hook-client":
					time.Sleep(time.Second)
					return errors.New("connection reset")
				}
				return nil
			})
			start := time.Now()
			w := get(t.Context(), ready.New(timeout, targets))
			require.Equal(t, timeout, time.Since(start))
			require.Equal(t, `{"errors":{"hook-client":"연결할 수 없습니다.","smokescreen":"제한 시간 안에 답하지 않았습니다."}}`,
				w.Body.String())
		})
	})
	t.Run("제한 시간이 지나 실패한 대상은 받은 오류와 상관없이 제한 시간으로 적는다", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			targets, _ := counted(func(ctx context.Context, name string) error {
				if name == "hook-client" {
					<-ctx.Done()
					return errors.New("rpc error: code = DeadlineExceeded")
				}
				return nil
			})
			w := get(t.Context(), ready.New(timeout, targets))
			require.Equal(t, `{"errors":{"hook-client":"제한 시간 안에 답하지 않았습니다."}}`, w.Body.String())
		})
	})
}
