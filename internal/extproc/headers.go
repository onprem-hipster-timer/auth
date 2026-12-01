package extproc

import (
	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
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
