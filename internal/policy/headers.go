package policy

import (
	"errors"
	"fmt"
	"strings"

	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	"golang.org/x/net/http/httpguts"
)

// Content-Type 헤더의 소문자 이름.
const contentTypeHeader = "content-type"

// ForwardedHeaders 는 Kratos로 넘기는 요청 헤더다. 쿠키는 넘기지 않는다(인증은 세션 토큰과 JWT로만 한다).
// content-length는 본문의 길이라 남긴다. 가상 헤더(:method, :path 등)는 건드리지 않는다.
var ForwardedHeaders = map[string]bool{
	"x-session-token":   true,
	"authorization":     true,
	"accept":            true,
	contentTypeHeader:   true,
	"x-forwarded-host":  true,
	"x-forwarded-proto": true,
	"content-length":    true,
}

// removedHeaders는 Kratos로 넘기지 않고 지울 요청 헤더의 이름이다. ForwardedHeaders와 extra 밖의 헤더를 지우고,
// settingsSubmit이면 Authorization도 지운다(설정 제출은 검사한 X-Session-Token의 세션으로만 처리된다).
func removedHeaders(headers *corev3.HeaderMap, settingsSubmit bool, extra map[string]bool) []string {
	var removed []string
	for _, h := range headers.GetHeaders() {
		key := strings.ToLower(h.GetKey())
		if strings.HasPrefix(key, ":") {
			continue
		}
		if !ForwardedHeaders[key] && !extra[key] || settingsSubmit && key == "authorization" {
			removed = append(removed, key)
		}
	}
	return removed
}

// 연결마다 다른 hop-by-hop 헤더. Kratos로 넘기는 헤더에 더할 수 없다.
var hopByHopHeaders = map[string]bool{
	"connection": true, "keep-alive": true, "proxy-connection": true, "proxy-authenticate": true,
	"proxy-authorization": true, "te": true, "trailer": true, "transfer-encoding": true, "upgrade": true,
}

// ParseClientIPHeader 는 클라이언트 주소를 담은 헤더 이름 설정을 읽어 소문자 이름을 돌려준다. 비어 있으면 빈 값이다.
// 헤더 이름으로 쓸 수 없는 값이나 가상 헤더(:로 시작)는 오류다.
func ParseClientIPHeader(value string) (string, error) {
	name := strings.ToLower(strings.TrimSpace(value))
	if name != "" && !httpguts.ValidHeaderFieldName(name) {
		return "", fmt.Errorf("헤더 이름이 아님: %q", value)
	}
	return name, nil
}

// ParseForwardHeaders 는 쉼표로 나눈 헤더 이름 목록을 읽어 소문자 이름의 집합을 돌려준다. 비어 있으면 빈 집합이다.
// 헤더 이름으로 쓸 수 없는 값, 가상 헤더, hop-by-hop 헤더, 빈 항목은 오류다.
func ParseForwardHeaders(value string) (map[string]bool, error) {
	names := map[string]bool{}
	if strings.TrimSpace(value) == "" {
		return names, nil
	}
	for _, item := range strings.Split(value, ",") {
		name := strings.ToLower(strings.TrimSpace(item))
		switch {
		case name == "":
			return nil, errors.New("빈 항목이 있음")
		case !httpguts.ValidHeaderFieldName(name):
			return nil, fmt.Errorf("헤더 이름이 아님: %q", item)
		case hopByHopHeaders[name]:
			return nil, fmt.Errorf("hop-by-hop 헤더는 넘길 수 없음: %q", item)
		}
		names[name] = true
	}
	return names, nil
}
