package extproctest

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	extprocv3 "github.com/envoyproxy/go-control-plane/envoy/service/ext_proc/v3"
	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/adapter/turnstile"
	"github.com/onprem-hipster-timer/auth/internal/extproc"
	"github.com/onprem-hipster-timer/auth/internal/policy"
)

const (
	loginPath   = "/identity/self-service/login?flow=a"
	guestHandle = "0b6f8f7e-1c2d-4e5f-8a9b-0c1d2e3f4a5b@guest.invalid"
)

func guestPassword(identifier string) string {
	return `{"method":"password","identifier":` + jsonString(identifier) + `,"password":"1234"}`
}

func TestProcessGuestLoginToken(t *testing.T) {
	t.Run("게스트 handle 로그인은 X-Turnstile-Token이 통과하면 넘기고 siteverify에 그 토큰을 보낸다", func(t *testing.T) {
		sv := &siteverify{}
		assertForwarded(t, submitWith(t, newGuestStreams(t, sv, nil)(), "POST", loginPath, jsonType, guestPassword(guestHandle), "x-turnstile-token", "token-from-widget"))
		calls := sv.calls()
		require.Len(t, calls, 1, "siteverify 요청 %+v", calls)
		require.Equal(t, "token-from-widget", calls[0].form.Get("response"))
	})
	t.Run("X-Turnstile-Token은 제거하지 않고 전달한다", func(t *testing.T) {
		resp := exchange(t, newGuestStreams(t, &siteverify{}, nil)(), &extprocv3.ProcessingRequest{Request: &extprocv3.ProcessingRequest_RequestHeaders{
			RequestHeaders: &extprocv3.HttpHeaders{Headers: headerMap(":method", "POST", ":path", loginPath, "content-type", jsonType, "x-turnstile-token", "t")},
		}})
		require.Empty(t, resp.GetRequestHeaders().GetResponse().GetHeaderMutation().GetRemoveHeaders(), "지우는 헤더")
	})
	for name, extra := range map[string][]string{
		"X-Turnstile-Token이 없는": nil,
		"X-Turnstile-Token이 빈":  {"x-turnstile-token", ""},
		"2049바이트 토큰을 보낸":        {"x-turnstile-token", strings.Repeat("a", 2049)},
	} {
		t.Run(name+" 게스트 handle 로그인은 siteverify를 부르지 않고 403 guest_verification_failed로 답한다", func(t *testing.T) {
			sv := &siteverify{}
			assertGuestVerificationFailed(t, submitWith(t, newGuestStreams(t, sv, nil)(), "POST", loginPath, jsonType, guestPassword(guestHandle), extra...))
			require.Empty(t, sv.calls(), "siteverify 요청")
		})
	}
	t.Run("2048바이트 토큰은 siteverify로 확인한다", func(t *testing.T) {
		sv := &siteverify{}
		assertForwarded(t, submitWith(t, newGuestStreams(t, sv, nil)(), "POST", loginPath, jsonType, guestPassword(guestHandle), "x-turnstile-token", strings.Repeat("a", 2048)))
		require.Len(t, sv.calls(), 1, "siteverify 요청")
	})
	t.Run("X-Turnstile-Token이 두 번 오면 첫 값으로 확인한다", func(t *testing.T) {
		sv := &siteverify{}
		assertForwarded(t, submitWith(t, newGuestStreams(t, sv, nil)(), "POST", loginPath, jsonType, guestPassword(guestHandle),
			"x-turnstile-token", "first", "x-turnstile-token", "second"))
		calls := sv.calls()
		require.Len(t, calls, 1, "siteverify 요청 %+v", calls)
		require.Equal(t, "first", calls[0].form.Get("response"))
	})
}

func TestProcessGuestLoginSiteverify(t *testing.T) {
	t.Run("siteverify가 success=false로 답하면 403 guest_verification_failed로 답한다", func(t *testing.T) {
		sv := &siteverify{body: `{"success":false}`}
		assertGuestVerificationFailed(t, submitWith(t, newGuestStreams(t, sv, nil)(), "POST", loginPath, jsonType, guestPassword(guestHandle), "x-turnstile-token", "t"))
	})
	for name, sv := range map[string]*siteverify{
		"500으로":              {status: 500},
		"JSON이 아닌 본문으로":      {body: "<html>"},
		"success 없는 JSON으로":  {body: `{"error-codes":[]}`},
		"문자열 success JSON으로": {body: `{"success":"true"}`},
	} {
		t.Run("siteverify가 "+name+" 답하면 503 guest_verification_unavailable로 답한다", func(t *testing.T) {
			resp := submitWith(t, newGuestStreams(t, sv, nil)(), "POST", loginPath, jsonType, guestPassword(guestHandle), "x-turnstile-token", "t")
			immediate := resp.GetImmediateResponse()
			require.Equal(t, 503, int(immediate.GetStatus().GetCode()), "응답 %v", resp)
			require.Equal(t, `{"error":{"id":"guest_verification_unavailable","code":503,`+
				`"status":"Service Unavailable","reason":"확인 서비스에 연결할 수 없습니다."}}`, string(immediate.GetBody()))
		})
	}
	t.Run("siteverify에 닿지 않으면 503으로 답한다", func(t *testing.T) {
		server := httptest.NewServer(http.NotFoundHandler())
		server.Close()
		stream := streams(t, &extproc.Server{Courier: &fakeCourier{}, Rules: policy.Rules{Guest: &policy.Guest{SchemaID: "guest", Turnstile: turnstile.New(server.URL, testSecret)}}})()
		resp := submitWith(t, stream, "POST", loginPath, jsonType, guestPassword(guestHandle), "x-turnstile-token", "t")
		require.Equal(t, 503, int(resp.GetImmediateResponse().GetStatus().GetCode()), "응답: %v", resp)
	})
	t.Run("같은 토큰으로 다시 로그인하면 siteverify를 부르지 않고 403으로 답한다", func(t *testing.T) {
		sv := &siteverify{}
		stream := newGuestStreams(t, sv, nil)
		assertForwarded(t, submitWith(t, stream(), "POST", loginPath, jsonType, guestPassword(guestHandle), "x-turnstile-token", "once"))
		assertGuestVerificationFailed(t, submitWith(t, stream(), "POST", loginPath, jsonType, guestPassword(guestHandle), "x-turnstile-token", "once"))
		require.Len(t, sv.calls(), 1, "siteverify 요청")
	})
}

func TestProcessGuestLoginHandle(t *testing.T) {
	handleSpellings := []string{
		strings.ToUpper(guestHandle),
		strings.Replace(guestHandle, "guest.invalid", "Guest.INVALID", 1),
		"  " + guestHandle + "  ",
		"\t" + strings.ToUpper(guestHandle) + "\n",
		"\v\f\r " + guestHandle + " \r\f\v",
	}
	for _, h := range handleSpellings {
		t.Run("표기가 다른 게스트 handle "+jsonString(h)+"도 토큰 없이 보내면 403으로 답한다", func(t *testing.T) {
			assertGuestVerificationFailed(t, submitWith(t, newGuestStreams(t, &siteverify{}, nil)(), "POST", loginPath, jsonType, guestPassword(h)))
		})
	}
	for _, h := range []string{
		strings.Replace(guestHandle, "guest.invalid", "ｇｕｅｓｔ．ｉｎｖａｌｉｄ", 1),
		strings.Replace(guestHandle, "@", "＠", 1),
		strings.Replace(guestHandle, "invalid", "İnvalid", 1),
		" " + guestHandle + "　",
	} {
		t.Run("ASCII 밖의 문자로 쓴 게스트 handle "+jsonString(h)+"은 siteverify를 부르지 않고 400 invalid_identifier로 답한다", func(t *testing.T) {
			sv := &siteverify{}
			assertInvalidIdentifier(t, submitWith(t, newGuestStreams(t, sv, nil)(), "POST", loginPath, jsonType, guestPassword(h), "x-turnstile-token", "t"))
			require.Empty(t, sv.calls(), "siteverify 요청")
		})
	}
	for _, key := range []string{"Identifier", "password_identifier", "PASSWORD_IDENTIFIER", "paſſword_identifier"} {
		t.Run("JSON 키 "+key+"에 둔 게스트 handle도 토큰 없이 보내면 403으로 답한다", func(t *testing.T) {
			assertGuestVerificationFailed(t, submitWith(t, newGuestStreams(t, &siteverify{}, nil)(), "POST", loginPath, jsonType,
				`{"method":"password","`+key+`":"`+guestHandle+`","password":"1234"}`))
		})
	}
	for _, key := range []string{"identifier", "Password_Identifier"} {
		t.Run("폼 필드 "+key+"에 둔 게스트 handle도 토큰 없이 보내면 403으로 답한다", func(t *testing.T) {
			assertGuestVerificationFailed(t, submitWith(t, newGuestStreams(t, &siteverify{}, nil)(), "POST", loginPath, formType,
				"method=password&"+key+"="+url.QueryEscape(guestHandle)+"&password=1234"))
		})
	}
	for _, body := range []string{
		`{"method":"code","identifier":"` + guestHandle + `"}`,
		`{"method":"identifier_first","identifier":"` + guestHandle + `"}`,
		`{"method":"webauthn","identifier":"` + guestHandle + `"}`,
	} {
		t.Run("method가 비밀번호가 아니어도 게스트 handle 로그인 "+body+"은 토큰 없이 보내면 403으로 답한다", func(t *testing.T) {
			assertGuestVerificationFailed(t, submitWith(t, newGuestStreams(t, &siteverify{}, nil)(), "POST", loginPath, jsonType, body))
		})
	}
	for _, path := range []string{"/identity/self-service/login/?flow=a", "/identity/Self-Service/Login", "/identity/self-service/LOGIN"} {
		t.Run("표기가 다른 로그인 경로 "+path+"의 게스트 handle 로그인도 토큰 없이 보내면 403으로 답한다", func(t *testing.T) {
			assertGuestVerificationFailed(t, submitWith(t, newGuestStreams(t, &siteverify{}, nil)(), "POST", path, jsonType, guestPassword(guestHandle)))
		})
	}
	for _, method := range []string{"PUT", "PATCH", "DELETE"} {
		t.Run(method+" 게스트 handle 로그인도 토큰 없이 보내면 403으로 답한다", func(t *testing.T) {
			assertGuestVerificationFailed(t, submitWith(t, newGuestStreams(t, &siteverify{}, nil)(), method, loginPath, jsonType, guestPassword(guestHandle)))
		})
	}
}

func TestProcessGuestLoginNotGuest(t *testing.T) {
	for _, body := range []string{
		guestPassword("member@example.com"),
		guestPassword("x@guest.invalid.example.com"),
		guestPassword("x@notguest.invalid"),
		guestPassword("guest.invalid"),
		guestPassword("x@guest.invalid."),
		`{"method":"password","password":"1234"}`,
	} {
		t.Run("게스트 handle이 아닌 로그인 "+body+"은 토큰 없이 넘기고 siteverify를 부르지 않는다", func(t *testing.T) {
			sv := &siteverify{}
			assertForwarded(t, submitWith(t, newGuestStreams(t, sv, nil)(), "POST", loginPath, jsonType, body))
			require.Empty(t, sv.calls(), "siteverify 요청")
		})
	}
}
