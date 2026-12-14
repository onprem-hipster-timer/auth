package extproctest

import (
	"testing"

	extprocconfigv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/ext_proc/v3"
	extprocv3 "github.com/envoyproxy/go-control-plane/envoy/service/ext_proc/v3"
	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/extproc"
)

const hydraIssuer = "https://auth.example.com/"

// hydraStream은 Issuer가 hydraIssuer인 Server에 path의 GET 요청 헤더를 보낸 스트림과 그 응답이다.
func hydraStream(t *testing.T, path string) (extprocv3.ExternalProcessor_ProcessClient, *extprocv3.ProcessingResponse) {
	t.Helper()
	stream := streams(t, &extproc.Server{Courier: &fakeCourier{}, Issuer: hydraIssuer})()
	return stream, exchange(t, stream, requestHeaders("GET", path, "", true))
}

func hydraResponseHeaders(pairs ...string) *extprocv3.ProcessingRequest {
	return &extprocv3.ProcessingRequest{Request: &extprocv3.ProcessingRequest_ResponseHeaders{
		ResponseHeaders: &extprocv3.HttpHeaders{Headers: headerMap(pairs...)},
	}}
}

func hydraResponseBody(body string) *extprocv3.ProcessingRequest {
	return &extprocv3.ProcessingRequest{Request: &extprocv3.ProcessingRequest_ResponseBody{
		ResponseBody: &extprocv3.HttpBody{Body: []byte(body), EndOfStream: true},
	}}
}

// setHeaders는 resp가 응답 헤더나 응답 본문에서 설정하는 헤더(이름 → 값)다.
func setHeaders(resp *extprocv3.ProcessingResponse) map[string]string {
	common := resp.GetResponseHeaders().GetResponse()
	if common == nil {
		common = resp.GetResponseBody().GetResponse()
	}
	out := map[string]string{}
	for _, h := range common.GetHeaderMutation().GetSetHeaders() {
		out[h.GetHeader().GetKey()] = string(h.GetHeader().GetRawValue())
	}
	return out
}

// assertBuffered는 resp가 응답 헤더에서 Content-Length를 지우고 응답 본문을 받도록 켜는지 검사한다.
func assertBuffered(t *testing.T, resp *extprocv3.ProcessingResponse) {
	t.Helper()
	require.Equal(t, extprocconfigv3.ProcessingMode_BUFFERED, resp.GetModeOverride().GetResponseBodyMode())
	mutation := resp.GetResponseHeaders().GetResponse().GetHeaderMutation()
	require.Equal(t, []string{"content-length"}, mutation.GetRemoveHeaders())
	require.Empty(t, mutation.GetSetHeaders())
}

func TestProcessHydraRequestHeaders(t *testing.T) {
	for _, path := range []string{"/oauth2/auth?client_id=c1", "/oauth2/auth/?client_id=c1", "/.well-known/openid-configuration",
		"/.well-known/oauth-authorization-server/"} {
		t.Run(path+" 요청은 넘기고 응답 헤더를 받도록 켠다", func(t *testing.T) {
			_, resp := hydraStream(t, path)
			require.NotNil(t, resp.GetRequestHeaders(), "응답 %v", resp)
			require.Equal(t, extprocconfigv3.ProcessingMode_SEND, resp.GetModeOverride().GetResponseHeaderMode())
		})
	}
	for _, path := range []string{"/oauth2/token", "/oauth2/authx", "/.well-known/jwks.json", "/consent"} {
		t.Run(path+" 요청은 넘기고 다음 단계를 켜지 않는다", func(t *testing.T) {
			_, resp := hydraStream(t, path)
			require.NotNil(t, resp.GetRequestHeaders(), "응답 %v", resp)
			require.Nil(t, resp.GetModeOverride())
		})
	}
}

func TestProcessHydraAuthorizationResponse(t *testing.T) {
	for _, c := range []struct{ name, location string }{
		{"303 인가 응답은 Location 쿼리", "http://127.0.0.1:9/cb?code=c1&state=s1"},
		{"303 오류 응답은 Location 프래그먼트", "http://127.0.0.1:9/cb#error=invalid_scope&state=s1"},
	} {
		t.Run("클라이언트로 가는 "+c.name+" 끝에 iss를 더한다", func(t *testing.T) {
			stream, _ := hydraStream(t, "/oauth2/auth?client_id=c1")
			resp := exchange(t, stream, hydraResponseHeaders(":status", "303", "location", c.location))
			require.Equal(t, map[string]string{"location": c.location + "&iss=https%3A%2F%2Fauth.example.com%2F"}, setHeaders(resp))
		})
	}
	for name, location := range map[string]string{
		"로그인 화면으로 가는 302":      "https://auth.example.com/?login_challenge=l1",
		"인가 서비스로 가는 302":       "https://auth.example.com/consent?consent_challenge=c1",
		"Hydra 오류 화면으로 가는 302": "https://auth.example.com/oauth2/fallbacks/error?error=invalid_client",
	} {
		t.Run(name+" 응답은 바꾸지 않는다", func(t *testing.T) {
			stream, _ := hydraStream(t, "/oauth2/auth?client_id=c1")
			resp := exchange(t, stream, hydraResponseHeaders(":status", "302", "location", location))
			require.NotNil(t, resp.GetResponseHeaders(), "응답 %v", resp)
			require.Empty(t, setHeaders(resp))
			require.Nil(t, resp.GetModeOverride())
		})
	}
	t.Run("form_post 인가 응답은 Content-Length를 지우고 본문을 받아 </form> 앞에 iss 입력을 더한다", func(t *testing.T) {
		stream, _ := hydraStream(t, "/oauth2/auth?client_id=c1")
		resp := exchange(t, stream, hydraResponseHeaders(":status", "200", "content-type", "text/html;charset=UTF-8"))
		assertBuffered(t, resp)
		body := `<form method="post" action="http://127.0.0.1:9/cb"><input type="hidden" name="code" value="c1"/></form>`
		resp = exchange(t, stream, hydraResponseBody(body))
		want := `<form method="post" action="http://127.0.0.1:9/cb"><input type="hidden" name="code" value="c1"/>` +
			`<input type="hidden" name="iss" value="https://auth.example.com/"/></form>`
		require.Equal(t, want, string(resp.GetResponseBody().GetResponse().GetBodyMutation().GetBody()))
		require.Empty(t, setHeaders(resp))
	})
	for name, pairs := range map[string][]string{
		"HTML이 아닌 200 응답":              {":status", "200", "content-type", "application/json"},
		"Content-Encoding이 있는 HTML 응답": {":status", "200", "content-type", "text/html", "content-encoding", "gzip"},
	} {
		t.Run(name+"은 본문을 받지 않는다", func(t *testing.T) {
			stream, _ := hydraStream(t, "/oauth2/auth?client_id=c1")
			resp := exchange(t, stream, hydraResponseHeaders(pairs...))
			require.Nil(t, resp.GetModeOverride())
		})
	}
}

func TestProcessHydraDiscovery(t *testing.T) {
	t.Run("discovery 문서의 200 응답은 Content-Length를 지우고 본문을 받아 끝에 authorization_response_iss_parameter_supported를 더한다", func(t *testing.T) {
		stream, _ := hydraStream(t, "/.well-known/openid-configuration")
		resp := exchange(t, stream, hydraResponseHeaders(":status", "200", "content-type", "application/json; charset=utf-8"))
		assertBuffered(t, resp)
		resp = exchange(t, stream, hydraResponseBody(`{"issuer":"https://auth.example.com/"}`))
		want := `{"issuer":"https://auth.example.com/","authorization_response_iss_parameter_supported":true}`
		require.Equal(t, want, string(resp.GetResponseBody().GetResponse().GetBodyMutation().GetBody()))
		require.Empty(t, setHeaders(resp))
	})
	t.Run("discovery 문서의 200 밖의 응답은 본문을 받지 않는다", func(t *testing.T) {
		stream, _ := hydraStream(t, "/.well-known/openid-configuration")
		resp := exchange(t, stream, hydraResponseHeaders(":status", "500", "content-type", "application/json"))
		require.NotNil(t, resp.GetResponseHeaders(), "응답 %v", resp)
		require.Nil(t, resp.GetModeOverride())
	})
	t.Run("JSON 객체가 아닌 discovery 본문은 바꾸지 않는다", func(t *testing.T) {
		stream, _ := hydraStream(t, "/.well-known/openid-configuration")
		exchange(t, stream, hydraResponseHeaders(":status", "200", "content-type", "application/json"))
		resp := exchange(t, stream, hydraResponseBody(`[]`))
		require.NotNil(t, resp.GetResponseBody(), "응답 %v", resp)
		require.Nil(t, resp.GetResponseBody().GetResponse().GetBodyMutation())
	})
}
