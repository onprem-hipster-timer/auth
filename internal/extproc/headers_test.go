package extproc

import (
	"testing"

	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	"google.golang.org/protobuf/types/known/structpb"
)

func headerMap(pairs ...string) *corev3.HeaderMap {
	m := &corev3.HeaderMap{}
	for i := 0; i < len(pairs); i += 2 {
		m.Headers = append(m.Headers, &corev3.HeaderValue{Key: pairs[i], RawValue: []byte(pairs[i+1])})
	}
	return m
}

func sourceAddress(address string) map[string]*structpb.Struct {
	return map[string]*structpb.Struct{"envoy.filters.http.ext_proc": {Fields: map[string]*structpb.Value{
		"source.address": structpb.NewStringValue(address),
	}}}
}

func TestClientIP(t *testing.T) {
	cases := []struct {
		name    string
		headers *corev3.HeaderMap
		address string
		header  string
		want    string
	}{
		{"설정한 헤더의 값을 쓴다", headerMap("x-client-ip", "203.0.113.1"), "10.0.0.1:0", "x-client-ip", "203.0.113.1"},
		{"설정한 헤더 값에 쉼표가 있으면 마지막 항목을 앞뒤 공백 없이 쓴다", headerMap("x-client-ip", "198.51.100.9, \t203.0.113.1 "), "10.0.0.1:0", "x-client-ip", "203.0.113.1"},
		{"설정한 헤더 값이 IP가 아니어도 그대로 쓴다", headerMap("x-client-ip", "unknown"), "127.0.0.1:1", "x-client-ip", "unknown"},
		{"설정한 헤더가 없으면 source.address의 IP를 쓴다", headerMap("x-forwarded-for", "203.0.113.1"), "198.51.100.2:5123", "x-client-ip", "198.51.100.2"},
		{"설정한 헤더가 비면 source.address의 IP를 쓴다", headerMap("x-client-ip", ""), "198.51.100.2:5123", "x-client-ip", "198.51.100.2"},
		{"설정한 헤더의 마지막 항목이 비면 source.address의 IP를 쓴다", headerMap("x-client-ip", "203.0.113.1, "), "198.51.100.2:5123", "x-client-ip", "198.51.100.2"},
		{"헤더를 설정하지 않으면 X-Forwarded-For가 있어도 source.address의 IP를 쓴다", headerMap("x-forwarded-for", "203.0.113.1"), "198.51.100.2:5123", "", "198.51.100.2"},
		{"다른 헤더를 설정하면 X-Forwarded-For는 보지 않는다", headerMap("x-forwarded-for", "203.0.113.1", "x-client-ip", "203.0.113.2"), "10.0.0.1:0", "x-client-ip", "203.0.113.2"},
		{"IPv6 source.address의 IP를 쓴다", headerMap(), "[2001:db8::1]:5123", "", "2001:db8::1"},
		{"source.address에 포트가 없으면 그대로 쓴다", headerMap(), "198.51.100.2", "", "198.51.100.2"},
		{"헤더도 source.address도 없으면 빈 값이다", headerMap(), "", "x-client-ip", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := clientIP(c.headers, sourceAddress(c.address), c.header); got != c.want {
				t.Fatalf("clientIP = %q", got)
			}
		})
	}
}
