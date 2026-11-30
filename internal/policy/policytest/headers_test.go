package policytest

import (
	"maps"
	"slices"
	"testing"

	extprocconfigv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/ext_proc/v3"
	extprocv3 "github.com/envoyproxy/go-control-plane/envoy/service/ext_proc/v3"

	"github.com/onprem-hipster-timer/auth/internal/policy"
)

// sentHeaders는 path로 가는 GET의 요청 헤더다. 클라이언트 주소 헤더와 그 밖의 헤더, 겹친 헤더와 대소문자가 다른 헤더를 담는다.
func sentHeaders(path string) *extprocv3.ProcessingRequest {
	return &extprocv3.ProcessingRequest{Request: &extprocv3.ProcessingRequest_RequestHeaders{
		RequestHeaders: &extprocv3.HttpHeaders{EndOfStream: true, Headers: headerMap(
			":method", "GET", ":path", path, ":authority", "api.example.com",
			"x-session-token", "ory_st_a", "authorization", "Bearer a", "accept", "application/json",
			"content-type", "application/json", "x-forwarded-host", "api.example.com", "x-forwarded-proto", "https",
			"x-client-ip", "203.0.113.7", "content-length", "0",
			"cookie", "a=1", "cookie", "b=2", "Cookie", "c=3", "x-origin-verify", "s", "x-turnstile-token", "t",
			"x-forwarded-for", "203.0.113.9", "user-agent", "u", "x-request-id", "r", "x-envoy-original-path", "/identity/x",
			"true-client-ip", "203.0.113.10", "X-Real-IP", "203.0.113.11", "x-real-ip", "203.0.113.12", "cf-connecting-ip", "203.0.113.13",
			"cf-ipcity", "c", "cf-ipcountry", "k",
		)},
	}}
}

func TestProcessHeaders(t *testing.T) {
	t.Run("Kratos로 가는 요청은 클라이언트 주소 헤더만 겹친 것과 대소문자가 다른 것까지 제거한다", func(t *testing.T) {
		resp := exchange(t, open(t, &fakeCourier{}), sentHeaders("/identity/sessions/whoami"))
		got := resp.GetRequestHeaders().GetResponse().GetHeaderMutation().GetRemoveHeaders()
		want := []string{"x-forwarded-for", "true-client-ip", "x-real-ip", "x-real-ip", "cf-connecting-ip", "cf-ipcity", "cf-ipcountry"}
		if !slices.Equal(got, want) {
			t.Fatalf("제거하는 헤더: %v", got)
		}
	})
	t.Run("ForwardHeaders에 지정한 클라이언트 주소 헤더는 제거하지 않는다", func(t *testing.T) {
		forward, err := policy.ParseForwardHeaders("True-Client-IP, x-real-ip")
		if err != nil {
			t.Fatal(err)
		}
		resp := exchange(t, streams(t, &policy.Server{Courier: &fakeCourier{}, ForwardHeaders: forward})(), sentHeaders("/identity/sessions/whoami"))
		got := resp.GetRequestHeaders().GetResponse().GetHeaderMutation().GetRemoveHeaders()
		want := []string{"x-forwarded-for", "cf-connecting-ip", "cf-ipcity", "cf-ipcountry"}
		if !slices.Equal(got, want) {
			t.Fatalf("제거하는 헤더: %v", got)
		}
	})
	t.Run("클라이언트 주소를 읽는 헤더를 설정해도 제거하는 헤더는 같다", func(t *testing.T) {
		resp := exchange(t, streams(t, &policy.Server{Courier: &fakeCourier{}, ClientIPHeader: "x-forwarded-for"})(), sentHeaders("/identity/sessions/whoami"))
		if got := resp.GetRequestHeaders().GetResponse().GetHeaderMutation().GetRemoveHeaders(); !slices.Contains(got, "x-forwarded-for") || slices.Contains(got, "x-client-ip") {
			t.Fatalf("제거하는 헤더: %v", got)
		}
	})
}

func TestProcessHeadersPrefix(t *testing.T) {
	t.Run("Hydra로 가는 요청은 헤더를 지우지 않고 넘긴다", func(t *testing.T) {
		resp := exchange(t, open(t, &fakeCourier{}), sentHeaders("/oauth2/token"))
		if resp.GetRequestHeaders() == nil || resp.GetRequestHeaders().GetResponse() != nil || resp.GetModeOverride() != nil {
			t.Fatalf("Hydra 요청을 바꿈: %v", resp)
		}
	})
	hydraPaths := []string{
		"/self-service/login?x=1",
		"/identity",
		"/identity?x=/identity/self-service/login",
		"/Identity/self-service/login?x=1",
		"/identity%2Fself-service/login?x=1",
		"//identity/self-service/login?x=1",
		"/identityx/self-service/login?x=1",
	}
	for _, path := range hydraPaths {
		t.Run("접두사 밖의 "+path+" POST는 깨진 본문이어도 본문을 받지 않고 헤더를 그대로 두고 넘긴다", func(t *testing.T) {
			resp := exchange(t, open(t, &fakeCourier{}), requestHeaders("POST", path, jsonType, false))
			if resp.GetRequestHeaders() == nil || resp.GetRequestHeaders().GetResponse() != nil || resp.GetModeOverride() != nil {
				t.Fatalf("Hydra 요청을 바꿈: %v", resp)
			}
		})
	}
	t.Run("접두사 아래의 /identity/identity/self-service/login은 Kratos 쪽 /identity/self-service/login이라 검사하지 않고 넘긴다", func(t *testing.T) {
		resp := exchange(t, open(t, &fakeCourier{}), requestHeaders("POST", "/identity/identity/self-service/login?x=1", jsonType, true))
		if resp.GetRequestHeaders() == nil {
			t.Fatalf("넘기지 않음: %v", resp)
		}
	})
	t.Run("접두사 아래의 로그인 제출은 쿼리 문자열 규칙으로 거절한다", func(t *testing.T) {
		assertUnreadableBody(t, exchange(t, open(t, &fakeCourier{}), requestHeaders("POST", "/identity/self-service/login?x=1", formType, true)))
	})
	t.Run("본문을 모아 받는 소셜 가입 제출도 요청 헤더 단계에서 헤더를 제거한다", func(t *testing.T) {
		resp := exchange(t, open(t, &fakeCourier{}), &extprocv3.ProcessingRequest{Request: &extprocv3.ProcessingRequest_RequestHeaders{
			RequestHeaders: &extprocv3.HttpHeaders{Headers: headerMap(
				":method", "POST", ":path", "/identity/self-service/registration?flow=a", "content-type", jsonType, "x-forwarded-for", "203.0.113.1",
			)},
		}})
		got := resp.GetRequestHeaders().GetResponse().GetHeaderMutation().GetRemoveHeaders()
		if resp.GetModeOverride().GetRequestBodyMode() != extprocconfigv3.ProcessingMode_BUFFERED || !slices.Equal(got, []string{"x-forwarded-for"}) {
			t.Fatalf("응답이 다름: %v", resp)
		}
	})
}

func TestParseForwardHeaders(t *testing.T) {
	t.Run("쉼표로 나눈 클라이언트 주소 헤더 이름을 앞뒤 공백 없이 소문자로 읽는다", func(t *testing.T) {
		got, err := policy.ParseForwardHeaders(" X-Forwarded-For ,TRUE-client-ip")
		if err != nil || !maps.Equal(got, map[string]bool{"x-forwarded-for": true, "true-client-ip": true}) {
			t.Fatalf("%v, %v", got, err)
		}
	})
	for _, value := range []string{"", "  "} {
		t.Run("빈 값 "+`"`+value+`"`+"은 빈 집합이다", func(t *testing.T) {
			if got, err := policy.ParseForwardHeaders(value); err != nil || len(got) != 0 {
				t.Fatalf("%v, %v", got, err)
			}
		})
	}
	for _, value := range []string{"x-forwarded-for,,x-real-ip", "x-real-ip,", "x-client-ip", "user-agent", ":path", "x-forwarded-for,cookie"} {
		t.Run(value+"은 오류다", func(t *testing.T) {
			if got, err := policy.ParseForwardHeaders(value); err == nil {
				t.Fatalf("오류가 아님: %v", got)
			}
		})
	}
}

func TestParseClientIPHeader(t *testing.T) {
	cases := []struct{ value, want string }{
		{"", ""},
		{"X-Client-IP", "x-client-ip"},
		{" x-forwarded-for ", "x-forwarded-for"},
	}
	for _, c := range cases {
		t.Run(`"`+c.value+`"은 `+`"`+c.want+`"`+"이다", func(t *testing.T) {
			if got, err := policy.ParseClientIPHeader(c.value); err != nil || got != c.want {
				t.Fatalf("%q, %v", got, err)
			}
		})
	}
	for _, value := range []string{":authority", "x client ip", "x-a,x-b"} {
		t.Run(value+"은 오류다", func(t *testing.T) {
			if _, err := policy.ParseClientIPHeader(value); err == nil {
				t.Fatal("오류가 아님")
			}
		})
	}
}
