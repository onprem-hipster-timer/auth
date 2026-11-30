package extproc

import (
	"fmt"
	"net/netip"
	"strings"

	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	"golang.org/x/net/http/httpguts"
	"google.golang.org/protobuf/types/known/structpb"
)

// 요청에서 읽는 헤더의 소문자 이름.
const (
	contentTypeHeader    = "content-type"
	turnstileTokenHeader = "x-turnstile-token"
)

// ParseClientIPHeader는 클라이언트 주소를 담은 헤더 이름 설정을 읽어 소문자 이름을 돌려준다. 비어 있으면 빈 값이다.
// 헤더 이름으로 쓸 수 없는 값이나 가상 헤더(:로 시작)는 오류다.
func ParseClientIPHeader(value string) (string, error) {
	name := strings.ToLower(strings.TrimSpace(value))
	if name != "" && !httpguts.ValidHeaderFieldName(name) {
		return "", fmt.Errorf("헤더 이름이 아님: %q", value)
	}
	return name, nil
}

// header는 이름이 같은 첫 헤더 값이다. Envoy는 값을 raw_value에 담는다.
func header(headers *corev3.HeaderMap, name string) string {
	if values := headerAll(headers, name); len(values) > 0 {
		return values[0]
	}
	return ""
}

// headerAll은 이름이 같은 헤더의 값 전부다.
func headerAll(headers *corev3.HeaderMap, name string) []string {
	var values []string
	for _, h := range headers.GetHeaders() {
		if h.GetKey() == name {
			if raw := h.GetRawValue(); raw != nil {
				values = append(values, string(raw))
			} else {
				values = append(values, h.GetValue())
			}
		}
	}
	return values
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
