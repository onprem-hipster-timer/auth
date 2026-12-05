package oauthflow_test

import (
	"errors"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/onprem-hipster-timer/auth/internal/clientid"
	"github.com/onprem-hipster-timer/auth/internal/clientid/clientconfig"
	"github.com/onprem-hipster-timer/auth/internal/clientid/oauthflow"
)

func TestLocation(t *testing.T) {
	a := oauthflow.Authorization{HydraRedirectURI: "http://127.0.0.1:5000/cb", RedirectURI: "http://localhost:5000/cb"}
	for location, want := range map[string]string{
		"http://127.0.0.1:5000/cb?code=c&state=s":         "http://localhost:5000/cb?code=c&state=s",
		"http://127.0.0.1:5000/cb#code=c":                 "http://localhost:5000/cb#code=c",
		"http://127.0.0.1:5000/cb":                        "http://localhost:5000/cb",
		"http://127.0.0.1:5000/cbx?code=c":                "http://127.0.0.1:5000/cbx?code=c",
		"http://127.0.0.1:50000/cb?code=c":                "http://127.0.0.1:50000/cb?code=c",
		"https://auth.example.com/oauth2/fallbacks/error": "https://auth.example.com/oauth2/fallbacks/error",
		"": "",
	} {
		t.Run(location+"의 인가 응답 주소를 되돌린다", func(t *testing.T) {
			assert.Equal(t, want, a.Location(location))
		})
	}
	t.Run("되돌릴 주소가 없으면 그대로다", func(t *testing.T) {
		assert.Equal(t, "http://127.0.0.1:5000/cb?code=c", oauthflow.Authorization{}.Location("http://127.0.0.1:5000/cb?code=c"))
	})
}

func TestTokenBody(t *testing.T) {
	service := oauthflow.New(clientid.Options{}, "http://127.0.0.1:1", clientconfig.Default())
	form := func(pairs ...string) string {
		v := url.Values{}
		for i := 0; i+1 < len(pairs); i += 2 {
			v.Add(pairs[i], pairs[i+1])
		}
		return v.Encode()
	}
	for _, host := range []string{"localhost", "[::1]"} {
		t.Run(host+" 표기의 redirect_uri는 127.0.0.1 표기로 바꾼다", func(t *testing.T) {
			body := form("grant_type", "authorization_code", "code", "c", "client_id", docURL, "redirect_uri",
				"http://"+host+":5000/cb", "code_verifier", "v")
			got, _ := url.ParseQuery(string(service.TokenBody([]byte(body))))
			assert.Equal(t, url.Values{"grant_type": {"authorization_code"}, "code": {"c"}, "client_id": {docURL},
				"redirect_uri": {"http://127.0.0.1:5000/cb"}, "code_verifier": {"v"}}, got)
		})
	}
	for name, body := range map[string]string{
		"127.0.0.1 표기의 redirect_uri": form("client_id", docURL, "redirect_uri", "http://127.0.0.1:5000/cb"),
		"https redirect_uri":         form("client_id", docURL, "redirect_uri", "https://app.example.com/cb"),
		"https 주소가 아닌 client_id":     form("client_id", "c1", "redirect_uri", "http://localhost:5000/cb"),
		"client_id가 둘인 본문":           form("client_id", docURL, "client_id", docURL, "redirect_uri", "http://localhost:5000/cb"),
		"redirect_uri가 둘인 본문":        form("client_id", docURL, "redirect_uri", "http://localhost:5000/cb", "redirect_uri", "http://localhost:5000/cb"),
		"redirect_uri가 없는 갱신 요청":     form("grant_type", "refresh_token", "client_id", docURL, "refresh_token", "r"),
		"읽을 수 없는 본문":                 "client_id=" + url.QueryEscape(docURL) + "&redirect_uri=http%3A%2F%2Flocalhost%2Fcb&%zz",
	} {
		t.Run(name+"는 바꾸지 않는다", func(t *testing.T) {
			assert.Equal(t, body, string(service.TokenBody([]byte(body))))
		})
	}
}

func TestStatus(t *testing.T) {
	t.Run("다시 시도할 수 있는 실패는 503이고 그 밖의 오류는 400이다", func(t *testing.T) {
		assert.Equal(t, 503, oauthflow.Status(&oauthflow.Error{Transient: true}))
		assert.Equal(t, 400, oauthflow.Status(&oauthflow.Error{}))
		assert.Equal(t, 400, oauthflow.Status(errors.New("x")))
	})
}

func TestClientRedirectURI(t *testing.T) {
	address := func(pairs ...string) string {
		v := url.Values{"client_id": {docURL}, "response_type": {"code"}}
		for i := 0; i+1 < len(pairs); i += 2 {
			v.Add(pairs[i], pairs[i+1])
		}
		return "https://auth.example.com/oauth2/auth?" + v.Encode()
	}
	for name, c := range map[string]struct{ requestURL, want string }{
		"https redirect_uri":             {address("redirect_uri", "https://app.example.com/cb"), "https://app.example.com/cb"},
		"127.0.0.1 표기의 루프백 redirect_uri": {address("redirect_uri", "http://127.0.0.1:5000/cb"), "http://127.0.0.1:5000/cb"},
		"localhost 표기 매개변수가 있는 redirect_uri": {address("redirect_uri", "http://127.0.0.1:5000/cb", oauthflow.HostParam, "localhost"),
			"http://localhost:5000/cb"},
		"[::1] 표기 매개변수가 있는 redirect_uri": {address("redirect_uri", "http://127.0.0.1:5000/cb", oauthflow.HostParam, "[::1]"),
			"http://[::1]:5000/cb"},
	} {
		t.Run(name+"를 클라이언트가 보낸 표기로 돌려준다", func(t *testing.T) {
			got, ok := oauthflow.ClientRedirectURI(c.requestURL)
			assert.True(t, ok)
			assert.Equal(t, c.want, got)
		})
	}
	for name, requestURL := range map[string]string{
		"redirect_uri가 없는 주소":     address(),
		"redirect_uri가 둘인 주소":     address("redirect_uri", "https://a.example.com/cb", "redirect_uri", "https://b.example.com/cb"),
		"되돌릴 수 없는 표기 매개변수가 있는 주소": address("redirect_uri", "https://app.example.com/cb", oauthflow.HostParam, "localhost"),
		"받지 않는 표기 매개변수가 있는 주소":    address("redirect_uri", "http://127.0.0.1:5000/cb", oauthflow.HostParam, "example.com"),
		"표기 매개변수가 둘인 주소":          address("redirect_uri", "http://127.0.0.1:5000/cb", oauthflow.HostParam, "localhost", oauthflow.HostParam, "localhost"),
		"구문 분석할 수 없는 주소":          "https://auth.example.com/%zz",
	} {
		t.Run(name+"는 돌려주지 않는다", func(t *testing.T) {
			_, ok := oauthflow.ClientRedirectURI(requestURL)
			assert.False(t, ok)
		})
	}
}
