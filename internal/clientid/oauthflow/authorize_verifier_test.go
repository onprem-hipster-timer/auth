package oauthflow_test

import (
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/clientid"
	"github.com/onprem-hipster-timer/auth/internal/clientid/oauthflow"
)

func TestAuthorizeVerifierRefused(t *testing.T) {
	e := newEnv(t, "https://app.example.com/cb", clientid.LoopbackScheme+"localhost/callback")
	for _, verifier := range []string{"login_verifier", "consent_verifier"} {
		for name, path := range map[string]string{
			"빈 " + verifier:             authPath("https://app.example.com/cb", verifier, ""),
			"공백뿐인 " + verifier:          authPath("https://app.example.com/cb", verifier, " \t"),
			"둘인 " + verifier:            authPath("https://app.example.com/cb", verifier, "v", verifier, "v"),
			"첫 값과 다음 값이 다른 " + verifier: authPath("https://app.example.com/cb", verifier, "v", verifier, ""),
			"첫 값이 빈 " + verifier + "와 값이 있는 다른 verifier": authPath("https://app.example.com/cb", verifier, "",
				map[string]string{"login_verifier": "consent_verifier", "consent_verifier": "login_verifier"}[verifier], "v"),
			"이름을 퍼센트 인코딩한 빈 " + verifier: "/oauth2/auth?" + url.Values{"client_id": {docURL}, "redirect_uri": {"https://app.example.com/cb"}}.Encode() +
				"&" + strings.Replace(verifier, "_", "%5F", 1) + "=",
		} {
			t.Run(name+"이 있는 요청은 넘기지 않는다", func(t *testing.T) {
				_, err := e.service.Authorize(t.Context(), path)
				requireRefused(t, err, false)
			})
		}
	}
}

func TestAuthorizeVerifierFirstRequest(t *testing.T) {
	e := newEnv(t, "https://app.example.com/cb", clientid.LoopbackScheme+"localhost/callback")
	for name, path := range map[string]string{
		"대소문자가 다른 이름의 verifier가 있는 요청":      authPath("https://app.example.com/cb", "Login_Verifier", "v", "CONSENT_VERIFIER", "v"),
		"; 때문에 읽을 수 없는 항목에 verifier가 있는 요청": authPath("https://app.example.com/cb") + "&login_verifier=v;x=1",
	} {
		t.Run(name+"은 처음 요청으로 보고 prompt에 login을 더한다", func(t *testing.T) {
			a, err := e.service.Authorize(t.Context(), path)
			require.NoError(t, err)
			assert.Equal(t, "login", query(t, a.Path).Get("prompt"), a.Path)
		})
	}
	t.Run("이름을 퍼센트 인코딩한 client_id도 client_id로 읽어 prompt에 login을 더한다", func(t *testing.T) {
		path := "/oauth2/auth?client%5Fid=" + url.QueryEscape(docURL) + "&redirect_uri=" + url.QueryEscape("https://app.example.com/cb")
		a, err := e.service.Authorize(t.Context(), path)
		require.NoError(t, err)
		assert.Equal(t, "login", query(t, a.Path).Get("prompt"), a.Path)
	})
	t.Run("대소문자가 다른 이름의 client_id만 있는 요청은 바꾸지 않는다", func(t *testing.T) {
		a, err := e.service.Authorize(t.Context(), "/oauth2/auth?Client_Id="+url.QueryEscape(docURL))
		require.NoError(t, err)
		assert.Equal(t, oauthflow.Authorization{}, a)
	})
	t.Run("앞뒤 공백이 있는 verifier는 다시 보낸 요청으로 보고 바꾸지 않는다", func(t *testing.T) {
		for _, verifier := range []string{"login_verifier", "consent_verifier"} {
			a, err := e.service.Authorize(t.Context(), authPath("https://app.example.com/cb", verifier, " v "))
			require.NoError(t, err, verifier)
			assert.Empty(t, a.Path, verifier)
		}
	})
	t.Run("빈 verifier와 함께 보낸 표기 매개변수는 처음 요청과 같이 다루지 않고 요청을 넘기지 않는다", func(t *testing.T) {
		_, err := e.service.Authorize(t.Context(), authPath(clientid.LoopbackScheme+"127.0.0.1:5000/callback", "login_verifier", "", oauthflow.HostParam, "localhost"))
		requireRefused(t, err, false)
	})
}

func TestAuthorizePromptTokens(t *testing.T) {
	e := newEnv(t, "https://app.example.com/cb")
	for sent, want := range map[string]string{
		"login\t": "login\t login", "\tlogin": "\tlogin login", "LOGIN": "LOGIN login", "none  login": "none  login",
		"login ": "login  login",
	} {
		t.Run("처음 요청의 prompt "+strconv.Quote(sent)+"는 공백으로 나눈 값에 login이 없으므로 "+strconv.Quote(want)+"로 넘긴다", func(t *testing.T) {
			a, err := e.service.Authorize(t.Context(), authPath("https://app.example.com/cb", "prompt", sent))
			require.NoError(t, err)
			assert.Equal(t, []string{want}, query(t, a.Path)["prompt"])
		})
	}
}
