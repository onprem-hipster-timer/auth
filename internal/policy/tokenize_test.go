package policy

import (
	"testing"

	extprocconfigv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/ext_proc/v3"
	extprocv3 "github.com/envoyproxy/go-control-plane/envoy/service/ext_proc/v3"
)

func TestTokenizeRequest(t *testing.T) {
	for path, want := range map[string]bool{
		"/sessions/whoami?tokenize_as=api":           true,
		"/sessions/whoami?tokenize_as=":              true,
		"/sessions/whoami?a=1&tokenize%5Fas=api":     true,
		"/sessions/whoami?%zz=1&tokenize_as=api":     true,
		"/sessions/whoami":                           false,
		"/sessions/whoami?tokenize=api":              false,
		"/sessions/whoami?Tokenize_As=api":           false,
		"/sessions/whoami/?tokenize_as=api":          false,
		"/sessions?tokenize_as=api":                  false,
		"/self-service/login?flow=a&tokenize_as=api": false,
		"/sessions/whoami?x=1;tokenize_as=api":       false,
	} {
		t.Run(path, func(t *testing.T) {
			if got := tokenizeRequest(path); got != want {
				t.Fatalf("%v", got)
			}
		})
	}
}

// tokenizeResponse는 path의 GET 요청을 보내고, 요청 헤더의 응답에 응답 헤더 단계만 켜졌는지 검사한 뒤 Kratos 응답 상태
// status에 대한 응답을 돌려준다.
func tokenizeResponse(t *testing.T, path, status string) *extprocv3.ProcessingResponse {
	t.Helper()
	stream := open(t, &fakeCourier{})
	mode := exchange(t, stream, requestHeaders("GET", path, "", true)).GetModeOverride()
	if mode.GetResponseHeaderMode() != extprocconfigv3.ProcessingMode_SEND ||
		mode.GetResponseBodyMode() != extprocconfigv3.ProcessingMode_NONE || mode.GetRequestBodyMode() != extprocconfigv3.ProcessingMode_NONE {
		t.Fatalf("처리 모드 %v", mode)
	}
	return exchange(t, stream, responseHeaders(status))
}

func TestProcessTokenize(t *testing.T) {
	for _, c := range []struct{ status, body string }{
		{"500", `{"error":{"id":"tokenize_failed","code":500,"status":"Internal Server Error","reason":"API 토큰을 발급할 수 없습니다."}}`},
		{"400", `{"error":{"id":"tokenize_failed","code":400,"status":"Bad Request","reason":"API 토큰을 발급할 수 없습니다."}}`},
		{"401", `{"error":{"id":"tokenize_failed","code":401,"status":"Unauthorized","reason":"API 토큰을 발급할 수 없습니다."}}`},
		{"302", `{"error":{"id":"tokenize_failed","code":302,"status":"Found","reason":"API 토큰을 발급할 수 없습니다."}}`},
	} {
		t.Run("토큰 변환 요청에 Kratos가 "+c.status+"로 응답하면 상태 코드는 유지하고 본문을 바꾼다", func(t *testing.T) {
			common := tokenizeResponse(t, "/identity/sessions/whoami?tokenize_as=api", c.status).GetResponseHeaders().GetResponse()
			set := common.GetHeaderMutation().GetSetHeaders()
			if common.GetStatus() != extprocv3.CommonResponse_CONTINUE_AND_REPLACE || string(common.GetBodyMutation().GetBody()) != c.body ||
				len(set) != 1 || set[0].GetHeader().GetKey() != "content-type" || string(set[0].GetHeader().GetRawValue()) != "application/json" {
				t.Fatalf("응답 %v", common)
			}
		})
	}
	for _, status := range []string{"200", "204"} {
		t.Run("토큰 변환 요청에 Kratos가 "+status+"로 응답하면 응답을 바꾸지 않는다", func(t *testing.T) {
			resp := tokenizeResponse(t, "/identity/sessions/whoami?tokenize_as=api", status)
			if resp.GetResponseHeaders() == nil || resp.GetResponseHeaders().GetResponse() != nil || resp.GetModeOverride() != nil {
				t.Fatalf("응답 %v", resp)
			}
		})
	}
	for _, path := range []string{"/identity/sessions/whoami", "/sessions/whoami?tokenize_as=api", "/identity/sessions/whoami?flow=a"} {
		t.Run(path+"는 응답 헤더를 받지 않는다", func(t *testing.T) {
			stream := open(t, &fakeCourier{})
			resp := exchange(t, stream, requestHeaders("GET", path, "", true))
			if resp.GetRequestHeaders() == nil || resp.GetModeOverride().GetResponseHeaderMode() != extprocconfigv3.ProcessingMode_DEFAULT {
				t.Fatalf("응답 %v", resp)
			}
		})
	}
}
