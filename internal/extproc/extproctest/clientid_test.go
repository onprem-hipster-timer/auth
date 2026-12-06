package extproctest

import (
	"net/http"
	"testing"

	extprocconfigv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/ext_proc/v3"
	extprocv3 "github.com/envoyproxy/go-control-plane/envoy/service/ext_proc/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/clientid/oauthflow"
	"github.com/onprem-hipster-timer/auth/internal/extproc"
	"github.com/onprem-hipster-timer/auth/internal/policy"
)

const urlClientAuth = "/oauth2/auth?client_id=https%3A%2F%2Fapp.example.com%2Fc.json&redirect_uri=x"

// clientIDStream은 ClientIDs가 ids인 Server에 ext_proc 스트림 하나를 연다.
func clientIDStream(t *testing.T, ids *fakeClientIDs) extprocv3.ExternalProcessor_ProcessClient {
	t.Helper()
	return streams(t, &extproc.Server{Courier: &fakeCourier{}, Issuer: hydraIssuer, ClientIDs: ids})()
}

// requestPath는 resp가 요청 헤더에서 설정하는 :path다.
func requestPath(resp *extprocv3.ProcessingResponse) string {
	for _, h := range resp.GetRequestHeaders().GetResponse().GetHeaderMutation().GetSetHeaders() {
		if h.GetHeader().GetKey() == ":path" {
			return string(h.GetHeader().GetRawValue())
		}
	}
	return ""
}

func TestProcessClientIDAuthorization(t *testing.T) {
	t.Run("인가 요청의 :path를 ClientIDs에 묻고 정한 :path로 바꿔 넘기며 응답 헤더를 받도록 켠다", func(t *testing.T) {
		ids := &fakeClientIDs{authorization: oauthflow.Authorization{Path: "/oauth2/auth?changed=1"}}
		resp := exchange(t, clientIDStream(t, ids), requestHeaders("GET", urlClientAuth, "", true))
		assert.Equal(t, "/oauth2/auth?changed=1", requestPath(resp))
		assert.Equal(t, extprocconfigv3.ProcessingMode_SEND, resp.GetModeOverride().GetResponseHeaderMode())
		assert.Equal(t, []string{urlClientAuth}, ids.paths)
	})
	t.Run("바꿀 :path가 없으면 요청 헤더를 바꾸지 않는다", func(t *testing.T) {
		resp := exchange(t, clientIDStream(t, &fakeClientIDs{}), requestHeaders("GET", urlClientAuth, "", true))
		require.NotNil(t, resp.GetRequestHeaders(), "응답 %v", resp)
		assert.Nil(t, resp.GetRequestHeaders().GetResponse())
	})
	t.Run("303 인가 응답의 Location을 원래 redirect URI로 되돌리고 iss를 더한다", func(t *testing.T) {
		ids := &fakeClientIDs{authorization: oauthflow.Authorization{
			HydraRedirectURI: "http://127.0.0.1:5000/cb", RedirectURI: "http://localhost:5000/cb"}}
		stream := clientIDStream(t, ids)
		exchange(t, stream, requestHeaders("GET", urlClientAuth, "", true))
		resp := exchange(t, stream, hydraResponseHeaders(":status", "303", "location", "http://127.0.0.1:5000/cb?code=c&state=s"))
		assert.Equal(t, map[string]string{"location": "http://localhost:5000/cb?code=c&state=s&iss=https%3A%2F%2Fauth.example.com%2F"},
			setHeaders(resp))
	})
	t.Run("본문이 있는 인가 요청은 본문을 받아 ClientIDs에 묻고 받으면 그대로 넘긴다", func(t *testing.T) {
		ids := &fakeClientIDs{}
		stream := clientIDStream(t, ids)
		resp := exchange(t, stream, requestHeaders("POST", "/oauth2/auth", formType, false))
		require.Equal(t, extprocconfigv3.ProcessingMode_BUFFERED, resp.GetModeOverride().GetRequestBodyMode())
		resp = exchange(t, stream, requestBody("client_id=c1"))
		require.NotNil(t, resp.GetRequestBody(), "응답 %v", resp)
		assert.Nil(t, resp.GetRequestBody().GetResponse().GetBodyMutation())
		assert.Equal(t, []string{"/oauth2/auth " + formType + " client_id=c1"}, ids.forms)
		assert.Empty(t, ids.paths)
	})
	t.Run("본문 없는 POST 인가 요청은 빈 본문으로 ClientIDs에 묻는다", func(t *testing.T) {
		ids := &fakeClientIDs{}
		exchange(t, clientIDStream(t, ids), requestHeaders("POST", "/oauth2/auth?client_id=c1", "", true))
		assert.Equal(t, []string{"/oauth2/auth?client_id=c1  "}, ids.forms)
	})
}

func TestProcessClientIDRefusals(t *testing.T) {
	for name, tc := range map[string]struct {
		err  *oauthflow.Error
		want policy.Response
	}{
		"다시 시도할 수 있는 실패는 503": {&oauthflow.Error{Transient: true}, policy.Response{Status: http.StatusServiceUnavailable,
			Body: `{"error":{"id":"invalid_client","code":503,"status":"Service Unavailable","reason":"클라이언트를 확인할 수 없습니다."}}`}},
		"그 밖의 실패는 400": {&oauthflow.Error{}, policy.Response{Status: http.StatusBadRequest,
			Body: `{"error":{"id":"invalid_client","code":400,"status":"Bad Request","reason":"클라이언트를 확인할 수 없습니다."}}`}},
	} {
		t.Run("ClientIDs가 받지 않는 인가 요청은 Hydra로 넘기지 않고 "+name+"로 답한다", func(t *testing.T) {
			resp := exchange(t, clientIDStream(t, &fakeClientIDs{err: tc.err}), requestHeaders("GET", urlClientAuth, "", true))
			immediate := resp.GetImmediateResponse()
			require.NotNil(t, immediate, "응답 %v", resp)
			assert.Equal(t, tc.want.Status, int(immediate.GetStatus().GetCode()))
			assert.Equal(t, tc.want.Body, string(immediate.GetBody()))
		})
	}
	t.Run("ClientIDs가 받지 않는 본문의 인가 요청은 400으로 답한다", func(t *testing.T) {
		stream := clientIDStream(t, &fakeClientIDs{err: &oauthflow.Error{}})
		exchange(t, stream, requestHeaders("POST", "/oauth2/auth", formType, false))
		resp := exchange(t, stream, requestBody("client_id=https%3A%2F%2Fapp.example.com%2Fc.json"))
		require.NotNil(t, resp.GetImmediateResponse(), "응답 %v", resp)
		assert.Equal(t, http.StatusBadRequest, int(resp.GetImmediateResponse().GetStatus().GetCode()))
	})
}
