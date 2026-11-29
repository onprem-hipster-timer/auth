package policy

import (
	"strings"

	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
)

// Kratos로 넘기는 요청 헤더. 쿠키는 넘기지 않는다(인증은 세션 토큰과 JWT로만 한다).
// content-length는 본문의 길이라 남긴다. 가상 헤더(:method, :path 등)는 건드리지 않는다
var forwardedHeaders = map[string]bool{
	"x-session-token":   true,
	"authorization":     true,
	"accept":            true,
	"content-type":      true,
	"x-forwarded-host":  true,
	"x-forwarded-proto": true,
	"cf-connecting-ip":  true,
	"content-length":    true,
}

// removedHeaders는 Kratos로 넘기지 않고 지울 요청 헤더의 이름이다. settingsSubmit이면 Authorization도 지운다
// (설정 제출은 검사한 X-Session-Token의 세션으로만 처리된다)
func removedHeaders(headers *corev3.HeaderMap, settingsSubmit bool) []string {
	var removed []string
	for _, h := range headers.GetHeaders() {
		key := strings.ToLower(h.GetKey())
		if !strings.HasPrefix(key, ":") && (!forwardedHeaders[key] || settingsSubmit && key == "authorization") {
			removed = append(removed, key)
		}
	}
	return removed
}
