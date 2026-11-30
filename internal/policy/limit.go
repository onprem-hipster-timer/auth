package policy

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/onprem-hipster-timer/auth/internal/envvar"
	"github.com/onprem-hipster-timer/auth/internal/layout"
)

// Limits는 요청 제한의 허용 횟수와 집계 기간이다. 제출은 키마다 지난 Window 안에 허용 횟수만큼 받는다. 키는 셋이다
//   - 메서드와 클라이언트 IP: PerIP번
//   - 메서드, 클라이언트 IP, 제출 경로, 식별자(normalizeIdentifier): PerIdentifier번
//   - 메서드와 설정 제출 세션의 identity(identity id가 없으면 클라이언트 IP): PerIdentity번
type Limits struct {
	PerIP, PerIdentifier, PerIdentity int
	Window                            time.Duration
}

// DefaultLimits는 환경 변수를 설정하지 않았을 때의 Limits다.
var DefaultLimits = Limits{PerIP: 60, PerIdentifier: 5, PerIdentity: 10, Window: 60 * time.Second}

// LimitsFromEnv는 요청 제한 환경 변수를 envvar.Var.PositiveInt로 읽는다. 하나라도 읽을 수 없으면 오류를 반환한다.
func LimitsFromEnv() (Limits, error) {
	var l Limits
	var seconds int
	for _, setting := range []struct {
		v   envvar.Var
		out *int
	}{
		{envvar.RateLimitPerIP, &l.PerIP},
		{envvar.RateLimitPerIdentifier, &l.PerIdentifier},
		{envvar.RateLimitPerIdentity, &l.PerIdentity},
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

// counted는 클라이언트 IP마다 세는 제출인지 답한다. POST·PUT·PATCH·DELETE는 모든 경로를 세되 설정 제출은 세지 않고,
// GET은 검사하는 제출 경로(inspectedSubmitPaths)만 센다.
func counted(r *request) bool {
	if r.method == http.MethodGet {
		return inspectedSubmitPaths[r.submitPath]
	}
	return submitMethods[r.method] && r.submitPath != layout.SettingsSubmitPath
}

// 요청 한도가 세는 GET 밖의 메서드.
var submitMethods = map[string]bool{
	http.MethodPost:   true,
	http.MethodPut:    true,
	http.MethodPatch:  true,
	http.MethodDelete: true,
}

// Counter는 요청 한도가 제출을 세는 곳이다(internal/ratelimit). Record는 key로 제출 하나를 세어, 지난 window 안에 받은 제출이
// limit번보다 적으면 받고(allowed가 true), 아니면 거절한다. retryAfter는 다시 받을 때까지 남은 초다.
type Counter interface {
	Record(ctx context.Context, key string, limit int, window time.Duration) (allowed bool, retryAfter int, err error)
}

const rateLimitedJSON = `{"detail":"요청 한도를 초과했습니다. 잠시 후 다시 시도해주세요.","retry_after":%d}`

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
		Response: Response{tooManyRequests.Status, fmt.Sprintf(tooManyRequests.Body, resetAfter)},
		Headers: []Header{
			{contentTypeHeader, jsonMediaType},
			{"retry-after", reset},
			{"x-ratelimit-limit", strconv.Itoa(limit)},
			{"x-ratelimit-remaining", "0"},
			{"x-ratelimit-reset", reset},
		},
	}
}
