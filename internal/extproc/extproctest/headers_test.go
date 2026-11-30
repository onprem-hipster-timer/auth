package extproctest

import (
	"testing"

	extprocconfigv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/ext_proc/v3"
	extprocv3 "github.com/envoyproxy/go-control-plane/envoy/service/ext_proc/v3"
	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/extproc"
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
	t.Run("Kratos로 가는 요청의 헤더는 클라이언트 주소 헤더까지 바꾸지 않고 넘긴다", func(t *testing.T) {
		resp := exchange(t, open(t, &fakeCourier{}), sentHeaders("/identity/sessions/whoami"))
		require.NotNil(t, resp.GetRequestHeaders(), "요청 헤더를 바꿈: %v", resp)
		require.Nil(t, resp.GetRequestHeaders().GetResponse(), "요청 헤더를 바꿈: %v", resp)
	})
}

func TestProcessHeadersPrefix(t *testing.T) {
	t.Run("Hydra로 가는 요청은 헤더를 지우지 않고 넘긴다", func(t *testing.T) {
		resp := exchange(t, open(t, &fakeCourier{}), sentHeaders("/oauth2/token"))
		require.NotNil(t, resp.GetRequestHeaders(), "Hydra 요청을 바꿈: %v", resp)
		require.Nil(t, resp.GetRequestHeaders().GetResponse(), "Hydra 요청을 바꿈: %v", resp)
		require.Nil(t, resp.GetModeOverride(), "Hydra 요청을 바꿈: %v", resp)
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
			require.NotNil(t, resp.GetRequestHeaders(), "Hydra 요청을 바꿈: %v", resp)
			require.Nil(t, resp.GetRequestHeaders().GetResponse(), "Hydra 요청을 바꿈: %v", resp)
			require.Nil(t, resp.GetModeOverride(), "Hydra 요청을 바꿈: %v", resp)
		})
	}
	t.Run("접두사 아래의 /identity/identity/self-service/login은 Kratos 쪽 /identity/self-service/login이라 검사하지 않고 넘긴다", func(t *testing.T) {
		resp := exchange(t, open(t, &fakeCourier{}), requestHeaders("POST", "/identity/identity/self-service/login?x=1", jsonType, true))
		require.NotNil(t, resp.GetRequestHeaders(), "넘기지 않음: %v", resp)
	})
	t.Run("접두사 아래의 폼 로그인 제출은 쿼리 문자열에 flow 밖의 키가 있어 본문을 받은 뒤 400 invalid_request_body로 거절한다", func(t *testing.T) {
		path := "/identity/self-service/login?x=1"
		assertUnreadableBody(t, submitBody(t, open(t, &fakeCourier{}), "POST", path, formType, validForm(path)))
	})
	t.Run("소셜 가입 제출은 헤더를 바꾸지 않고 본문을 모아 받는다", func(t *testing.T) {
		resp := exchange(t, open(t, &fakeCourier{}), &extprocv3.ProcessingRequest{Request: &extprocv3.ProcessingRequest_RequestHeaders{
			RequestHeaders: &extprocv3.HttpHeaders{Headers: headerMap(
				":method", "POST", ":path", "/identity/self-service/registration?flow=a", "content-type", jsonType, "x-forwarded-for", "203.0.113.1",
			)},
		}})
		require.Equal(t, extprocconfigv3.ProcessingMode_BUFFERED, resp.GetModeOverride().GetRequestBodyMode(), "응답 %v", resp)
		require.Nil(t, resp.GetRequestHeaders().GetResponse(), "응답 %v", resp)
	})
}

func TestParseClientIPHeader(t *testing.T) {
	cases := []struct{ value, want string }{
		{"", ""},
		{"X-Client-IP", "x-client-ip"},
		{" x-forwarded-for ", "x-forwarded-for"},
	}
	for _, c := range cases {
		t.Run(`"`+c.value+`"은 `+`"`+c.want+`"`+"이다", func(t *testing.T) {
			got, err := extproc.ParseClientIPHeader(c.value)
			require.NoError(t, err)
			require.Equal(t, c.want, got)
		})
	}
	for _, value := range []string{":authority", "x client ip", "x-a,x-b"} {
		t.Run(value+"은 오류다", func(t *testing.T) {
			_, err := extproc.ParseClientIPHeader(value)
			require.Error(t, err)
		})
	}
}
