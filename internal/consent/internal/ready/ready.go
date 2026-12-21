// Package ready는 인가 서비스(internal/consent)가 GET layout.ReadyPath에 답하는 핸들러다. 요청을 받을 때만 대상을 모두
// 동시에 확인해, 제한 시간 안에 모두 준비됐으면 200 {"status":"ok"}, 아니면 503 apierror.NotReady로 답한다. 확인하는 동안
// 온 요청은 대상을 다시 확인하지 않고 그 확인의 결과를 받는다. 끝난 확인의 결과는 두지 않는다.
package ready

import (
	"context"
	"errors"
	"net/http"
	"time"

	"golang.org/x/sync/singleflight"

	"github.com/onprem-hipster-timer/auth/internal/apierror"
	"github.com/onprem-hipster-timer/auth/internal/consent/internal/reply"
)

// ErrNotReady는 대상이 준비되지 않았다고 답했다는 오류다.
var ErrNotReady = errors.New("준비되지 않음")

// Check는 대상 하나를 확인한다. 준비됐으면 nil, 준비되지 않았다고 답하면 ErrNotReady, 연결할 수 없으면 그 밖의 오류다.
type Check func(ctx context.Context) error

// Checker는 대상을 확인해 GET layout.ReadyPath에 답한다.
type Checker struct {
	timeout time.Duration
	targets []Target
	calls   singleflight.Group
}

// New는 targets를 timeout 안에 확인하는 Checker다.
func New(timeout time.Duration, targets []Target) *Checker {
	return &Checker{timeout: timeout, targets: targets}
}

// ServeHTTP는 진행 중인 확인이 있으면 그 결과를, 없으면 새로 확인한 결과를 응답한다. 확인은 요청과 상관없는 문맥에서 하므로
// 요청한 쪽이 끊어도 함께 기다리던 요청은 결과를 받는다.
func (c *Checker) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	result := c.calls.DoChan("", func() (any, error) { return c.check(), nil })
	select {
	case res := <-result:
		reasons, _ := res.Val.(map[string]string)
		if len(reasons) == 0 {
			reply.JSON(w, http.StatusOK, `{"status":"ok"}`)
			return
		}
		reply.Refusal(w, apierror.NotReady.Response(reasons))
	case <-r.Context().Done():
	}
}

// check는 대상을 모두 동시에 확인하고 준비되지 않은 대상의 이유를 반환한다. 제한 시간까지 돌아오지 않은 대상은 기다리지 않는다.
func (c *Checker) check() map[string]string {
	ctx, cancel := context.WithTimeout(context.Background(), c.timeout)
	defer cancel()
	type outcome struct {
		name, reason string
	}
	outcomes := make(chan outcome, len(c.targets))
	for _, t := range c.targets {
		go func() { outcomes <- outcome{t.Name, reason(ctx, t.Check(ctx))} }()
	}
	reasons := map[string]string{}
	for _, t := range c.targets {
		reasons[t.Name] = apierror.TargetTimedOut
	}
	for range c.targets {
		select {
		case o := <-outcomes:
			if o.reason == "" {
				delete(reasons, o.name)
			} else {
				reasons[o.name] = o.reason
			}
		case <-ctx.Done():
			return reasons
		}
	}
	return reasons
}

// reason은 ctx로 확인한 대상이 돌려준 err의 이유다. 준비됐으면 빈 값이다.
func reason(ctx context.Context, err error) string {
	switch {
	case err == nil:
		return ""
	case ctx.Err() != nil:
		return apierror.TargetTimedOut
	case errors.Is(err, ErrNotReady):
		return apierror.TargetNotReady
	default:
		return apierror.TargetUnreachable
	}
}
