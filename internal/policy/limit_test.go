package policy

import (
	"testing"
	"time"

	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	extprocv3 "github.com/envoyproxy/go-control-plane/envoy/service/ext_proc/v3"
	"google.golang.org/protobuf/types/known/structpb"
)

// clock은 테스트가 옮기는 시계다.
type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

// newTestStore는 시계를 c로 둔 MemoryLimitStore다.
func newTestStore() (*MemoryLimitStore, *clock) {
	c := &clock{t: time.Date(2026, 11, 29, 0, 0, 0, 0, time.UTC)}
	s := NewMemoryLimitStore()
	s.now = c.now
	return s, c
}

// newTestLimiter는 newTestStore로 세는 SubmitLimiter다.
func newTestLimiter() (*SubmitLimiter, *clock) {
	s, c := newTestStore()
	return NewSubmitLimiter(s, DefaultLimits), c
}

func sourceAddress(address string) map[string]*structpb.Struct {
	return map[string]*structpb.Struct{"envoy.filters.http.ext_proc": {Fields: map[string]*structpb.Value{
		"source.address": structpb.NewStringValue(address),
	}}}
}

// 단위 테스트가 클라이언트 주소를 담는 헤더.
const testClientIPHeader = "x-client-ip"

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

// fromIP는 ip를 testClientIPHeader에 담은 요청 헤더다.
func fromIP(method, path, contentType, ip string, endOfStream bool) *extprocv3.ProcessingRequest {
	return &extprocv3.ProcessingRequest{
		Request: &extprocv3.ProcessingRequest_RequestHeaders{RequestHeaders: &extprocv3.HttpHeaders{
			Headers:     headerMap(":method", method, ":path", path, "content-type", contentType, testClientIPHeader, ip),
			EndOfStream: endOfStream,
		}},
		Attributes: sourceAddress("127.0.0.1:40000"),
	}
}

func assertRateLimited(t *testing.T, resp *extprocv3.ProcessingResponse) {
	t.Helper()
	immediate := resp.GetImmediateResponse()
	if immediate.GetStatus().GetCode() != 429 {
		t.Fatalf("429로 답하지 않음: %v", resp)
	}
	want := `{"detail":"요청 한도를 초과했습니다. 잠시 후 다시 시도해주세요.","retry_after":61}`
	if string(immediate.GetBody()) != want {
		t.Fatalf("본문이 다름: %s", immediate.GetBody())
	}
	got := map[string]string{}
	for _, h := range immediate.GetHeaders().GetSetHeaders() {
		got[h.GetHeader().GetKey()] = string(h.GetHeader().GetRawValue())
	}
	wantHeaders := map[string]string{
		"content-type": "application/json", "retry-after": "61", "x-ratelimit-limit": "60",
		"x-ratelimit-remaining": "0", "x-ratelimit-reset": "61",
	}
	if len(got) != len(wantHeaders) {
		t.Fatalf("헤더가 다름: %v", got)
	}
	for k, v := range wantHeaders {
		if got[k] != v {
			t.Fatalf("헤더가 다름: %v", got)
		}
	}
}

func requestHeadersFrom(method, path, address string) *extprocv3.ProcessingRequest {
	return &extprocv3.ProcessingRequest{
		Request: &extprocv3.ProcessingRequest_RequestHeaders{RequestHeaders: &extprocv3.HttpHeaders{
			Headers: headerMap(":method", method, ":path", path), EndOfStream: true,
		}},
		Attributes: sourceAddress(address),
	}
}

func headerValues(resp *extprocv3.ProcessingResponse) []*corev3.HeaderValue {
	var values []*corev3.HeaderValue
	for _, h := range resp.GetImmediateResponse().GetHeaders().GetSetHeaders() {
		values = append(values, h.GetHeader())
	}
	return values
}
