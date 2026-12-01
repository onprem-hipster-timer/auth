package policy

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/onprem-hipster-timer/auth/internal/apierror"
	"github.com/onprem-hipster-timer/auth/internal/config/envvar"
)

// DefaultLimits는 환경 변수를 설정하지 않았을 때의 Limits다.
var DefaultLimits = Limits{PerIdentifier: 5, Window: 60 * time.Second}

// LimitsFromEnv는 요청 제한 환경 변수를 envvar.Var.PositiveInt로 읽는다. 하나라도 읽을 수 없으면 오류를 반환한다.
func LimitsFromEnv() (Limits, error) {
	var l Limits
	var seconds int
	for _, setting := range []struct {
		v   envvar.Var
		out *int
	}{
		{envvar.RateLimitPerIdentifier, &l.PerIdentifier},
		{envvar.RateLimitWindow, &seconds},
	} {
		n, err := setting.v.PositiveInt()
		if err != nil {
			return Limits{}, fmt.Errorf("%s: %w", setting.v.Name, err)
		}
		*setting.out = n
	}
	l.Window = time.Duration(seconds) * time.Second
	return l, nil
}

// 식별자별 요청 제한이 세는 메서드.
var submitMethods = map[string]bool{
	http.MethodPost:   true,
	http.MethodPut:    true,
	http.MethodPatch:  true,
	http.MethodDelete: true,
}

// Counter는 요청 한도가 제출을 세는 곳이다(internal/adapter/ratelimit). Record는 key로 제출 하나를 세어, 지난 window 안에 받은 제출이
// limit번보다 적으면 받고(allowed가 true), 아니면 거절한다. retryAfter는 다시 받을 때까지 남은 초다.
type Counter interface {
	Record(ctx context.Context, key string, limit int, window time.Duration) (allowed bool, retryAfter int, err error)
}

// limitRefusal은 key로 제출 하나를 Counter로 세고, Limits.Window 안에 limit번을 넘으면 429 응답을 돌려준다. 저장소가 오류를
// 돌려주면 로그를 남기고 502로 답한다.
func (rules *Rules) limitRefusal(ctx context.Context, key string, limit int) *Refusal {
	allowed, resetAfter, err := rules.Counter.Record(ctx, key, limit, rules.Limits.Window)
	if err != nil {
		log.Printf("요청 한도 저장소를 쓸 수 없음: %v", err)
		return errorResponse(limitStoreUnavailable)
	}
	if allowed {
		return nil
	}
	log.Printf("요청 한도(%d초에 %d번)를 넘은 제출을 거절함", int(rules.Limits.Window.Seconds()), limit)
	return rateLimited(resetAfter, limit)
}

func rateLimited(resetAfter, limit int) *Refusal {
	reset := strconv.Itoa(resetAfter)
	return &Refusal{
		Response: apierror.RateLimited.Response(resetAfter),
		Headers: []Header{
			{contentTypeHeader, jsonMediaType},
			{"retry-after", reset},
			{"x-ratelimit-limit", strconv.Itoa(limit)},
			{"x-ratelimit-remaining", "0"},
			{"x-ratelimit-reset", reset},
		},
	}
}
