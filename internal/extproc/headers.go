package extproc

import (
	"net/netip"

	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	"google.golang.org/protobuf/types/known/structpb"
)

// 요청에서 읽는 헤더의 소문자 이름.
const (
	contentTypeHeader    = "content-type"
	turnstileTokenHeader = "x-turnstile-token"
)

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

// clientIP는 제출을 세고 접근 기록에 남기는 클라이언트 주소다. Envoy가 보낸 source.address(Envoy가 정한 클라이언트 주소)의 IP다.
func clientIP(attributes map[string]*structpb.Struct) string {
	address := attributes["envoy.filters.http.ext_proc"].GetFields()["source.address"].GetStringValue()
	if addrPort, err := netip.ParseAddrPort(address); err == nil {
		return addrPort.Addr().String()
	}
	return address
}
