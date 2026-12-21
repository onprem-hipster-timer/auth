package ready_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/consent/internal/ready"
)

func TestCheckerShared(t *testing.T) {
	t.Run("확인하는 동안 온 요청은 대상을 다시 확인하지 않고 같은 결과를 받는다", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			release := make(chan struct{})
			targets, calls := counted(func(_ context.Context, name string) error {
				<-release
				if name == "hydra" {
					return ready.ErrNotReady
				}
				return nil
			})
			c := ready.New(timeout, targets)
			const requests = 20
			bodies := make([]string, requests)
			var wg sync.WaitGroup
			for i := range requests {
				wg.Go(func() { bodies[i] = get(t.Context(), c).Body.String() })
			}
			synctest.Wait()
			close(release)
			wg.Wait()
			for _, name := range names {
				require.Equal(t, int64(1), calls[name].Load(), "%s를 확인한 횟수", name)
			}
			for _, body := range bodies {
				require.Equal(t, `{"errors":{"hydra":"준비되지 않았습니다."}}`, body)
			}
		})
	})
	t.Run("확인이 끝난 뒤 온 요청은 대상을 다시 확인한다", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			targets, calls := counted(func(context.Context, string) error {
				time.Sleep(time.Second)
				return nil
			})
			c := ready.New(timeout, targets)
			get(t.Context(), c)
			time.Sleep(time.Millisecond)
			get(t.Context(), c)
			for _, name := range names {
				require.Equal(t, int64(2), calls[name].Load(), "%s를 확인한 횟수", name)
			}
		})
	})
}

func TestCheckerRequesterGone(t *testing.T) {
	t.Run("먼저 요청한 쪽이 끊어도 확인을 멈추지 않고 기다리던 요청이 결과를 받는다", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			release := make(chan struct{})
			canceled := make(chan string, len(names))
			targets, calls := counted(func(ctx context.Context, name string) error {
				<-release
				if ctx.Err() != nil {
					canceled <- name
				}
				return nil
			})
			c := ready.New(timeout, targets)
			first, cancel := context.WithCancel(t.Context())
			firstDone := make(chan struct{})
			go func() {
				get(first, c)
				close(firstDone)
			}()
			synctest.Wait()
			var second *httptest.ResponseRecorder
			secondDone := make(chan struct{})
			go func() {
				second = get(t.Context(), c)
				close(secondDone)
			}()
			synctest.Wait()
			cancel()
			<-firstDone
			close(release)
			<-secondDone
			require.Equal(t, http.StatusOK, second.Code)
			require.Empty(t, canceled, "요청한 쪽이 끊은 뒤 끝난 확인")
			for _, name := range names {
				require.Equal(t, int64(1), calls[name].Load(), "%s를 확인한 횟수", name)
			}
		})
	})
}
