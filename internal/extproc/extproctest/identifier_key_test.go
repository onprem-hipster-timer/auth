package extproctest

import (
	"regexp"
	"testing"

	extprocv3 "github.com/envoyproxy/go-control-plane/envoy/service/ext_proc/v3"
	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
	"github.com/onprem-hipster-timer/auth/internal/extproc"
	"github.com/onprem-hipster-timer/auth/internal/policy"
)

const memberLogin = `{"method":"password","identifier":"member@example.com","password":"x"}`

// keyStreams는 식별자 키를 넘기는 Server를 띄운다.
func keyStreams(t *testing.T) func() extprocv3.ExternalProcessor_ProcessClient {
	t.Helper()
	return streams(t, &extproc.Server{Courier: &fakeCourier{}, Rules: policy.Rules{LimitIdentifiers: true}})
}

// submitFrom은 ip에서 contentType 본문 body로 method path 제출 하나를 보내고 마지막 답을 돌려준다.
func submitFrom(t *testing.T, stream func() extprocv3.ExternalProcessor_ProcessClient, method, path, ip, contentType, body string) *extprocv3.ProcessingResponse {
	t.Helper()
	s := stream()
	if resp := exchange(t, s, fromIP(method, path, contentType, ip, false)); resp.GetRequestHeaders() == nil {
		return resp
	}
	return exchange(t, s, requestBody(body))
}

// limitKey는 resp가 Envoy에 넘긴 식별자 키다. 없으면 빈 값이다.
func limitKey(resp *extprocv3.ProcessingResponse) string {
	ns := resp.GetDynamicMetadata().GetFields()[layout.IdentifierLimitNamespace]
	return ns.GetStructValue().GetFields()[layout.IdentifierLimitKey].GetStringValue()
}

var hexKey = regexp.MustCompile(`^[0-9a-f]{64}$`)

func TestProcessIdentifierKey(t *testing.T) {
	stream := keyStreams(t)
	login := "/identity/self-service/login?flow=a"
	plain := submitFrom(t, stream, "POST", login, "203.0.113.1", jsonType, memberLogin)
	key := limitKey(plain)
	t.Run("넘기는 로그인 제출에는 식별자가 드러나지 않는 SHA-256 키를 붙인다", func(t *testing.T) {
		require.NotNil(t, plain.GetRequestBody(), "거절함: %v", plain)
		require.Regexp(t, hexKey, key)
		require.NotContains(t, plain.GetDynamicMetadata().String(), "member")
		require.Len(t, plain.GetDynamicMetadata().GetFields(), 1)
	})
	same := []struct{ name, path, ip, contentType, body string }{
		{"다른 IP", login, "198.51.100.9", jsonType, memberLogin},
		{"대문자와 앞뒤 공백이 있는 식별자", login, "203.0.113.1", jsonType, `{"method":"password","identifier":" MEMBER@Example.com\t"}`},
		{"password_identifier", login, "203.0.113.1", jsonType, `{"method":"password","password_identifier":"member@example.com"}`},
		{"폼 본문", login, "203.0.113.1", formType, "method=password&identifier=Member%40example.com&password=x"},
		{"대소문자와 끝 슬래시가 다른 경로", "/identity/Self-Service/Login/?flow=b", "203.0.113.2", jsonType, memberLogin},
	}
	for _, c := range same {
		t.Run(c.name+"의 같은 식별자 제출은 같은 키다", func(t *testing.T) {
			require.Equal(t, key, limitKey(submitFrom(t, stream, "POST", c.path, c.ip, c.contentType, c.body)))
		})
	}
	different := []struct{ name, method, path, body string }{
		{"다른 식별자", "POST", login, `{"method":"password","identifier":"other@example.com"}`},
		{"다른 제출 경로", "POST", "/identity/self-service/recovery?flow=a", `{"method":"code","email":"member@example.com"}`},
		{"다른 메서드", "PUT", login, memberLogin},
	}
	for _, c := range different {
		t.Run(c.name+"의 제출은 다른 키다", func(t *testing.T) {
			got := limitKey(submitFrom(t, stream, c.method, c.path, "203.0.113.1", jsonType, c.body))
			require.Regexp(t, hexKey, got)
			require.NotEqual(t, key, got)
		})
	}
	for path, body := range map[string]string{
		"/identity/self-service/registration?flow=a": `{"method":"password","password":"x","traits":{"email":"member@example.com"}}`,
		"/identity/self-service/verification?flow=a": `{"method":"code","email":"member@example.com"}`,
	} {
		t.Run(path+" 제출에도 키를 붙인다", func(t *testing.T) {
			require.Regexp(t, hexKey, limitKey(submitFrom(t, stream, "POST", path, "203.0.113.1", jsonType, body)))
		})
	}
}

func TestProcessIdentifierKeyAbsent(t *testing.T) {
	stream := keyStreams(t)
	refused := []struct{ name, path, body string }{
		{"본문을 읽을 수 없는", "/identity/self-service/login?flow=a", `{"method":`},
		{"ASCII 밖의 식별자가 있는", "/identity/self-service/login?flow=a", `{"method":"password","identifier":"İnfo@mail.test"}`},
		{"쿼리 문자열에 flow 밖의 키가 있는", "/identity/self-service/login?flow=a&x=1", memberLogin},
		{"method가 없는", "/identity/self-service/login?flow=a", `{"identifier":"member@example.com"}`},
	}
	for _, c := range refused {
		t.Run(c.name+" 제출은 거절하고 키를 붙이지 않는다", func(t *testing.T) {
			resp := submitFrom(t, stream, "POST", c.path, "203.0.113.1", jsonType, c.body)
			require.NotNil(t, resp.GetImmediateResponse(), "넘김: %v", resp)
			require.Nil(t, resp.GetDynamicMetadata())
		})
	}
	t.Run("식별자가 없는 가입 제출에는 키를 붙이지 않는다", func(t *testing.T) {
		resp := submitFrom(t, stream, "POST", "/identity/self-service/registration?flow=a", "203.0.113.1", jsonType, `{"method":"oidc","provider":"example"}`)
		require.NotNil(t, resp.GetRequestBody(), "거절함: %v", resp)
		require.Nil(t, resp.GetDynamicMetadata())
	})
	t.Run("본문 없는 제출의 요청 헤더 답에는 키를 붙이지 않는다", func(t *testing.T) {
		resp := exchange(t, stream(), fromIP("POST", "/identity/self-service/login/api", "", "203.0.113.1", true))
		require.NotNil(t, resp.GetRequestHeaders(), "거절함: %v", resp)
		require.Nil(t, resp.GetDynamicMetadata())
	})
	t.Run("요청 제한을 끈 Server는 키를 붙이지 않는다", func(t *testing.T) {
		off := streams(t, &extproc.Server{Courier: &fakeCourier{}})
		resp := submitFrom(t, off, "POST", "/identity/self-service/login?flow=a", "203.0.113.1", jsonType, memberLogin)
		require.NotNil(t, resp.GetRequestBody(), "거절함: %v", resp)
		require.Nil(t, resp.GetDynamicMetadata())
	})
}
