package extproctest

import (
	"testing"

	extprocconfigv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/ext_proc/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/clientid/oauthflow"
)

func TestProcessClientIDToken(t *testing.T) {
	t.Run("토큰 요청은 본문을 받고 응답 헤더는 받지 않는다", func(t *testing.T) {
		resp := exchange(t, clientIDStream(t, &fakeClientIDs{}), requestHeaders("POST", "/oauth2/token", formType, false))
		require.NotNil(t, resp.GetRequestHeaders(), "응답 %v", resp)
		assert.Equal(t, extprocconfigv3.ProcessingMode_BUFFERED, resp.GetModeOverride().GetRequestBodyMode())
		assert.NotEqual(t, extprocconfigv3.ProcessingMode_SEND, resp.GetModeOverride().GetResponseHeaderMode())
	})
	t.Run("ClientIDs가 바꾼 토큰 요청 본문과 그 길이로 넘긴다", func(t *testing.T) {
		stream := clientIDStream(t, &fakeClientIDs{tokenBody: "changed=1"})
		exchange(t, stream, requestHeaders("POST", "/oauth2/token", formType, false))
		resp := exchange(t, stream, requestBody("grant_type=authorization_code"))
		common := resp.GetRequestBody().GetResponse()
		assert.Equal(t, "changed=1", string(common.GetBodyMutation().GetBody()))
		require.Len(t, common.GetHeaderMutation().GetSetHeaders(), 1)
		assert.Equal(t, "9", string(common.GetHeaderMutation().GetSetHeaders()[0].GetHeader().GetRawValue()))
	})
	t.Run("토큰 요청의 본문을 ClientIDs에 알리고 바꾸지 않았으면 그대로 넘긴다", func(t *testing.T) {
		ids := &fakeClientIDs{}
		stream := clientIDStream(t, ids)
		exchange(t, stream, requestHeaders("POST", "/oauth2/token", formType, false))
		resp := exchange(t, stream, requestBody("grant_type=refresh_token"))
		require.NotNil(t, resp.GetRequestBody(), "응답 %v", resp)
		assert.Nil(t, resp.GetRequestBody().GetResponse().GetBodyMutation())
		assert.Equal(t, []string{formType + "  grant_type=refresh_token"}, ids.tokens)
	})
	t.Run("토큰 요청의 Content-Type과 Authorization을 ClientIDs에 알린다", func(t *testing.T) {
		ids := &fakeClientIDs{}
		stream := clientIDStream(t, ids)
		req := requestHeaders("POST", "/oauth2/token", "multipart/form-data; boundary=b0", false)
		headers := req.GetRequestHeaders().GetHeaders()
		headers.Headers = append(headers.Headers, headerMap("authorization", "Basic YTo=").GetHeaders()...)
		exchange(t, stream, req)
		exchange(t, stream, requestBody("x"))
		assert.Equal(t, []string{"multipart/form-data; boundary=b0 Basic YTo= x"}, ids.tokens)
	})
	t.Run("본문 없는 토큰 요청과 GET 토큰 요청은 다음 단계를 켜지 않는다", func(t *testing.T) {
		for _, req := range [][2]string{{"POST", "true"}, {"GET", "true"}, {"GET", "false"}} {
			resp := exchange(t, clientIDStream(t, &fakeClientIDs{}), requestHeaders(req[0], "/oauth2/token", formType, req[1] == "true"))
			require.NotNil(t, resp.GetRequestHeaders(), "응답 %v", resp)
			assert.Equal(t, extprocconfigv3.ProcessingMode_NONE, resp.GetModeOverride().GetRequestBodyMode(), req)
			assert.Equal(t, extprocconfigv3.ProcessingMode_DEFAULT, resp.GetModeOverride().GetResponseHeaderMode(), req)
		}
	})
}

func TestProcessClientIDDiscovery(t *testing.T) {
	t.Run("ClientIDs가 있으면 discovery 문서에 client_id_metadata_document_supported를 더한다", func(t *testing.T) {
		stream := clientIDStream(t, &fakeClientIDs{})
		exchange(t, stream, requestHeaders("GET", "/.well-known/oauth-authorization-server", "", true))
		exchange(t, stream, hydraResponseHeaders(":status", "200", "content-type", "application/json"))
		resp := exchange(t, stream, hydraResponseBody(`{"issuer":"https://auth.example.com/"}`))
		want := `{"issuer":"https://auth.example.com/","authorization_response_iss_parameter_supported":true,` +
			`"client_id_metadata_document_supported":true}`
		assert.JSONEq(t, want, string(resp.GetResponseBody().GetResponse().GetBodyMutation().GetBody()))
	})
}

func TestProcessClientIDTokenRefusal(t *testing.T) {
	for name, tc := range map[string]struct {
		status  int
		body    string
		headers map[string]string
	}{
		"다시 시도할 수 없는 실패의 토큰 요청은 Hydra로 넘기지 않고 400 invalid_client로 답한다": {400, `{"error":"invalid_client"}`,
			map[string]string{"content-type": "application/json", "cache-control": "no-store", "pragma": "no-cache"}},
		"다시 시도할 수 있는 실패의 토큰 요청은 Hydra로 넘기지 않고 503과 Retry-After로 답한다": {503, `{"error":"temporarily_unavailable"}`,
			map[string]string{"content-type": "application/json", "cache-control": "no-store", "pragma": "no-cache",
				"retry-after": "60"}},
	} {
		t.Run(name, func(t *testing.T) {
			stream := clientIDStream(t, &fakeClientIDs{err: &oauthflow.Error{Transient: tc.status == 503}})
			exchange(t, stream, requestHeaders("POST", "/oauth2/token", formType, false))
			resp := exchange(t, stream, requestBody("grant_type=refresh_token")).GetImmediateResponse()
			require.NotNil(t, resp)
			require.Equal(t, tc.status, int(resp.GetStatus().GetCode()))
			require.Equal(t, tc.body, string(resp.GetBody()))
			headers := map[string]string{}
			for _, h := range resp.GetHeaders().GetSetHeaders() {
				headers[h.GetHeader().GetKey()] = string(h.GetHeader().GetRawValue())
			}
			require.Equal(t, tc.headers, headers)
		})
	}
}
