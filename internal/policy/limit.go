package policy

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"time"

	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	extprocv3 "github.com/envoyproxy/go-control-plane/envoy/service/ext_proc/v3"
	typev3 "github.com/envoyproxy/go-control-plane/envoy/type/v3"
	"google.golang.org/protobuf/types/known/structpb"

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

// LimitsFromEnv는 요청 제한 환경 변수를 EnvVar.PositiveInt로 읽는다. 하나라도 읽을 수 없으면 오류를 반환한다.
func LimitsFromEnv() (Limits, error) {
	var l Limits
	var seconds int
	for _, setting := range []struct {
		v   EnvVar
		out *int
	}{
		{RateLimitPerIPEnv, &l.PerIP},
		{RateLimitPerIdentifierEnv, &l.PerIdentifier},
		{RateLimitPerIdentityEnv, &l.PerIdentity},
		{RateLimitWindowEnv, &seconds},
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

// clientIP는 제출을 세고 접근 기록에 남기는 클라이언트 주소다. name(소문자 헤더 이름)이 비어 있지 않으면 그 헤더 값의
// 마지막 쉼표 뒤 항목(앞뒤 공백 없이)이다. Envoy는 같은 헤더가 여럿이면 쉼표로 이어 하나로 보낸다.
// name이 비었거나, 헤더가 없거나, 그 항목이 비었으면 Envoy가 보낸 source.address(연결한 쪽 주소)의 IP다.
func clientIP(headers *corev3.HeaderMap, attributes map[string]*structpb.Struct, name string) string {
	if name != "" {
		value := header(headers, name)
		if last := strings.TrimSpace(value[strings.LastIndex(value, ",")+1:]); last != "" {
			return last
		}
	}
	address := attributes["envoy.filters.http.ext_proc"].GetFields()["source.address"].GetStringValue()
	if addrPort, err := netip.ParseAddrPort(address); err == nil {
		return addrPort.Addr().String()
	}
	return address
}

// SubmitLimiter는 키마다 지난 limits.Window 안에 받은 제출을 LimitStore로 세어 허용 횟수만큼 받는다.
type SubmitLimiter struct {
	store  LimitStore
	limits Limits
}

// NewSubmitLimiter는 store로 limits만큼 세는 SubmitLimiter다.
func NewSubmitLimiter(store LimitStore, limits Limits) *SubmitLimiter {
	return &SubmitLimiter{store: store, limits: limits}
}

const rateLimitedJSON = `{"detail":"요청 한도를 초과했습니다. 잠시 후 다시 시도해주세요.","retry_after":%d}`

// refusal은 key로 제출 하나를 세고, limit번을 넘으면 429 응답을 돌려준다. 저장소가 오류를 돌려주면 로그를 남기고
// 502로 답한다.
func (l *SubmitLimiter) refusal(ctx context.Context, key string, limit int) *extprocv3.ProcessingResponse {
	allowed, resetAfter, err := l.store.Record(ctx, key, limit, l.limits.Window)
	if err != nil {
		log.Printf("요청 한도 저장소를 쓸 수 없음: %v", err)
		return errorResponse(limitStoreUnavailable)
	}
	if allowed {
		return nil
	}
	log.Printf("요청 한도(%d초에 %d번)를 넘은 제출을 거절함", int(l.limits.Window.Seconds()), limit)
	return rateLimited(resetAfter, limit)
}

func rateLimited(resetAfter, limit int) *extprocv3.ProcessingResponse {
	reset := strconv.Itoa(resetAfter)
	var headers []*corev3.HeaderValueOption
	for _, h := range [][2]string{
		{contentTypeHeader, jsonMediaType},
		{"retry-after", reset},
		{"x-ratelimit-limit", strconv.Itoa(limit)},
		{"x-ratelimit-remaining", "0"},
		{"x-ratelimit-reset", reset},
	} {
		headers = append(headers, &corev3.HeaderValueOption{Header: &corev3.HeaderValue{Key: h[0], RawValue: []byte(h[1])}})
	}
	return &extprocv3.ProcessingResponse{Response: &extprocv3.ProcessingResponse_ImmediateResponse{
		ImmediateResponse: &extprocv3.ImmediateResponse{
			Status:  &typev3.HttpStatus{Code: tooManyRequests.Status},
			Headers: &extprocv3.HeaderMutation{SetHeaders: headers},
			Body:    []byte(fmt.Sprintf(tooManyRequests.Body, resetAfter)),
		},
	}}
}
