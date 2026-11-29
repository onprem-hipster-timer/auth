package policy

import (
	"strings"
	"testing"

	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	extprocv3 "github.com/envoyproxy/go-control-plane/envoy/service/ext_proc/v3"
)

func TestNormalizeIdentifier(t *testing.T) {
	cases := []struct{ name, value, want string }{
		{"대문자는 소문자로 바꾼다", "Member@Example.COM", "member@example.com"},
		{"앞뒤의 ASCII 공백 여섯 가지를 뗀다", " \t\n\v\f\rmember@example.com\r\f\v\n\t ", "member@example.com"},
		{"U+001C~U+001F는 떼지 않는다", "\x1cmember@example.com\x1f", "\x1cmember@example.com\x1f"},
		{"가운데 공백은 남긴다", "mem ber@example.com", "mem ber@example.com"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := normalizeIdentifier(c.value); got != c.want {
				t.Fatalf("normalizeIdentifier(%q) = %q", c.value, got)
			}
		})
	}
}

func TestIdentifierKey(t *testing.T) {
	login := func(contentType, body string) (string, bool) {
		return identifierKey(&request{method: "POST", submitPath: "/self-service/login", contentType: contentType, clientIP: "203.0.113.1"}, []byte(body))
	}
	plain, _ := login(jsonType, `{"identifier":"info@mail.test"}`)
	t.Run("키에는 식별자 대신 해시가 들어간다", func(t *testing.T) {
		if strings.Contains(plain, "info") || strings.Contains(plain, "mail.test") || !strings.HasPrefix(plain, "POST 203.0.113.1 ") {
			t.Fatalf("키: %q", plain)
		}
	})
	same := []struct{ name, contentType, body string }{
		{"대문자 식별자", jsonType, `{"identifier":"INFO@MAIL.TEST"}`},
		{"앞뒤 공백이 있는 식별자", jsonType, `{"identifier":"\t info@mail.test \n"}`},
		{"password_identifier", jsonType, `{"password_identifier":"Info@Mail.Test"}`},
		{"폼의 대문자 키", formType, "Identifier=info%40mail.test"},
	}
	for _, c := range same {
		t.Run(c.name+"는 같은 키다", func(t *testing.T) {
			if key, ok := login(c.contentType, c.body); !ok || key != plain {
				t.Fatalf("키 %q, %v", key, ok)
			}
		})
	}
	blank, _ := login(jsonType, `{"identifier":""}`)
	oneSlot := []struct{ name, contentType, body string }{
		{"식별자가 둘", jsonType, `{"identifier":"a@example.com","password_identifier":"b@example.com"}`},
		{"폼 식별자가 둘", formType, "identifier=a&password_identifier=b"},
		{"ſ로 쓴 식별자 키까지 식별자가 둘", jsonType, `{"identifier":"a@example.com","paſſword_identifier":"b@example.com"}`},
		{"수 식별자", jsonType, `{"identifier":123}`},
		{"배열 식별자", jsonType, `{"identifier":["a@example.com"]}`},
		{"객체 식별자", jsonType, `{"identifier":{"address":"a@example.com"}}`},
	}
	for _, c := range oneSlot {
		t.Run(c.name+"는 빈 식별자와 같은 한 칸으로 센다", func(t *testing.T) {
			if key, ok := login(c.contentType, c.body); !ok || key != blank || key == plain {
				t.Fatalf("키 %q, %v", key, ok)
			}
		})
	}
	for _, body := range []string{`{"method":"password"}`, `{"identifier":null}`} {
		t.Run(body+"는 식별자로 세지 않는다", func(t *testing.T) {
			if _, ok := login(jsonType, body); ok {
				t.Fatal("셈")
			}
		})
	}
	t.Run("같은 식별자라도 제출 경로·메서드·IP가 다르면 다른 키다", func(t *testing.T) {
		recovery, _ := identifierKey(&request{method: "POST", submitPath: "/self-service/recovery", contentType: jsonType, clientIP: "203.0.113.1"}, []byte(`{"email":"info@mail.test"}`))
		put, _ := identifierKey(&request{method: "PUT", submitPath: "/self-service/login", contentType: jsonType, clientIP: "203.0.113.1"}, []byte(`{"identifier":"info@mail.test"}`))
		other, _ := identifierKey(&request{method: "POST", submitPath: "/self-service/login", contentType: jsonType, clientIP: "203.0.113.2"}, []byte(`{"identifier":"info@mail.test"}`))
		if recovery == plain || put == plain || other == plain {
			t.Fatal("같은 키")
		}
	})
	t.Run("설정 제출은 식별자로 세지 않는다", func(t *testing.T) {
		if _, ok := identifierKey(&request{method: "POST", submitPath: "/self-service/settings", contentType: jsonType}, []byte(`{"traits":{"email":"a@b.c"}}`)); ok {
			t.Fatal("셈")
		}
	})
}

// loginFrom은 ip가 identifier로 로그인 제출 하나를 보내고 그 답을 돌려준다.
func loginFrom(t *testing.T, stream func() extprocv3.ExternalProcessor_ProcessClient, path, ip, body string) *extprocv3.ProcessingResponse {
	t.Helper()
	s := stream()
	if resp := exchange(t, s, fromIP("POST", path, jsonType, ip, false)); resp.GetRequestHeaders() == nil {
		return resp
	}
	return exchange(t, s, requestBody(body))
}

// newIdentifierLimitStreams는 testClientIPHeader로 클라이언트 주소를 읽고 제출을 세는 Server를 띄우고, 그 Limiter의 시계를
// 돌려준다.
func newIdentifierLimitStreams(t *testing.T) (func() extprocv3.ExternalProcessor_ProcessClient, *clock) {
	t.Helper()
	l, c := newTestLimiter()
	return streams(t, &Server{Courier: &fakeCourier{}, Limiter: l, ClientIPHeader: testClientIPHeader}), c
}

// passedBody는 본문 단계에서 거절하지 않고 넘겼는지 답한다.
func passedBody(resp *extprocv3.ProcessingResponse) bool { return resp.GetRequestBody() != nil }

const memberLogin = `{"method":"password","identifier":"member@example.com","password":"x"}`

func TestProcessIdentifierLimit(t *testing.T) {
	t.Run("같은 IP의 같은 식별자 로그인은 5번까지 넘기고 6번째는 한도 5의 429로 답한다", func(t *testing.T) {
		stream, _ := newIdentifierLimitStreams(t)
		for i := range 5 {
			if resp := loginFrom(t, stream, "/identity/self-service/login?flow=a", "203.0.113.1", memberLogin); !passedBody(resp) {
				t.Fatalf("%d번째를 거절함: %v", i+1, resp)
			}
		}
		resp := loginFrom(t, stream, "/identity/self-service/login?flow=a", "203.0.113.1", memberLogin)
		if resp.GetImmediateResponse().GetStatus().GetCode() != 429 || header(&corev3.HeaderMap{Headers: headerValues(resp)}, "x-ratelimit-limit") != "5" {
			t.Fatalf("6번째: %v", resp)
		}
	})
	t.Run("경로 표기와 식별자 표기가 달라도 같은 제출 경로·식별자면 함께 센다", func(t *testing.T) {
		stream, _ := newIdentifierLimitStreams(t)
		bodies := []string{memberLogin, `{"identifier":"MEMBER@example.com"}`, `{"identifier":" member@example.com\t"}`, `{"password_identifier":"member@example.com"}`, memberLogin}
		paths := []string{"/identity/self-service/login", "/identity/self-service/login/", "/identity/Self-Service/Login", "/identity/self-service/login?flow=b", "/identity/self-service/login"}
		for i := range 5 {
			if resp := loginFrom(t, stream, paths[i], "203.0.113.1", bodies[i]); !passedBody(resp) {
				t.Fatalf("%d번째를 거절함: %v", i+1, resp)
			}
		}
		if resp := loginFrom(t, stream, "/identity/self-service/login", "203.0.113.1", memberLogin); resp.GetImmediateResponse().GetStatus().GetCode() != 429 {
			t.Fatalf("6번째: %v", resp)
		}
	})
	t.Run("한 식별자가 한도에 닿아도 다른 식별자, 다른 IP, 다른 제출 경로는 넘긴다", func(t *testing.T) {
		stream, _ := newIdentifierLimitStreams(t)
		for range 5 {
			loginFrom(t, stream, "/identity/self-service/login", "203.0.113.1", memberLogin)
		}
		others := []struct{ path, ip, body string }{
			{"/identity/self-service/login", "203.0.113.1", `{"identifier":"other@example.com"}`},
			{"/identity/self-service/login", "203.0.113.2", memberLogin},
			{"/identity/self-service/recovery", "203.0.113.1", `{"method":"code","email":"member@example.com"}`},
		}
		for _, o := range others {
			if resp := loginFrom(t, stream, o.path, o.ip, o.body); !passedBody(resp) {
				t.Fatalf("%+v를 거절함: %v", o, resp)
			}
		}
	})
	t.Run("한도에 닿은 식별자도 60초가 지나면 다시 넘긴다", func(t *testing.T) {
		stream, c := newIdentifierLimitStreams(t)
		for range 5 {
			loginFrom(t, stream, "/identity/self-service/login", "203.0.113.1", memberLogin)
		}
		c.t = c.t.Add(DefaultLimits.Window)
		if resp := loginFrom(t, stream, "/identity/self-service/login", "203.0.113.1", memberLogin); !passedBody(resp) {
			t.Fatalf("거절함: %v", resp)
		}
	})
}

func TestProcessIdentifierLimitNotCounted(t *testing.T) {
	t.Run("식별자가 없는 가입 제출은 식별자로 세지 않아 10번 넘긴다", func(t *testing.T) {
		stream, _ := newIdentifierLimitStreams(t)
		for i := range 10 {
			if resp := loginFrom(t, stream, "/identity/self-service/registration", "203.0.113.1", `{"method":"oidc","provider":"example"}`); !passedBody(resp) {
				t.Fatalf("%d번째를 거절함: %v", i+1, resp)
			}
		}
	})
	t.Run("ASCII 밖의 식별자로 거절한 제출은 식별자로 세지 않는다", func(t *testing.T) {
		stream, _ := newIdentifierLimitStreams(t)
		for range 5 {
			assertInvalidIdentifier(t, loginFrom(t, stream, "/identity/self-service/login", "203.0.113.1", `{"identifier":"İnfo@mail.test"}`))
		}
		for i := range 5 {
			if resp := loginFrom(t, stream, "/identity/self-service/login", "203.0.113.1", `{"identifier":"info@mail.test"}`); !passedBody(resp) {
				t.Fatalf("%d번째를 거절함: %v", i+1, resp)
			}
		}
	})
	t.Run("본문의 표현으로 거절한 제출은 식별자로 세지 않는다", func(t *testing.T) {
		stream, _ := newIdentifierLimitStreams(t)
		for range 5 {
			assertUnreadableBody(t, loginFrom(t, stream, "/identity/self-service/login", "203.0.113.1", `{"identifier":"info@mail.test","traits.email":"x"}`))
		}
		if resp := loginFrom(t, stream, "/identity/self-service/login", "203.0.113.1", `{"identifier":"info@mail.test"}`); !passedBody(resp) {
			t.Fatalf("거절함: %v", resp)
		}
	})
	t.Run("쿼리 문자열 규칙으로 거절한 제출도 식별자로 세어 6번째는 429로 답한다", func(t *testing.T) {
		stream, _ := newIdentifierLimitStreams(t)
		for range 5 {
			assertUnreadableBody(t, loginFrom(t, stream, "/identity/self-service/login?flow=a&x=1", "203.0.113.1", memberLogin))
		}
		if resp := loginFrom(t, stream, "/identity/self-service/login?flow=a&x=1", "203.0.113.1", memberLogin); resp.GetImmediateResponse().GetStatus().GetCode() != 429 {
			t.Fatalf("6번째: %v", resp)
		}
	})
	t.Run("IP 한도에 걸린 로그인 제출은 식별자 한도보다 먼저 한도 60의 429로 답한다", func(t *testing.T) {
		stream, _ := newIdentifierLimitStreams(t)
		for range 60 {
			exchange(t, stream(), fromIP("POST", "/identity/x", "", "203.0.113.1", true))
		}
		assertRateLimited(t, loginFrom(t, stream, "/identity/self-service/login", "203.0.113.1", memberLogin))
	})
}
