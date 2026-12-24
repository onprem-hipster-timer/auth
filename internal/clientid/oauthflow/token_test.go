package oauthflow_test

import (
	"context"
	"encoding/base64"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/clientid"
	"github.com/onprem-hipster-timer/auth/internal/clientid/clientconfig"
	"github.com/onprem-hipster-timer/auth/internal/clientid/oauthflow"
)

func TestTokenBody(t *testing.T) {
	service := oauthflow.New(clientid.Listener(), "http://127.0.0.1:1", clientconfig.Default())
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
			got, _ := url.ParseQuery(string(service.TokenBody(t.Context(), []byte(body))))
			assert.Equal(t, url.Values{"grant_type": {"authorization_code"}, "code": {"c"}, "client_id": {docURL},
				"redirect_uri": {"http://127.0.0.1:5000/cb"}, "code_verifier": {"v"}}, got)
		})
	}
	for _, host := range []string{"localhost", "[::1]"} {
		t.Run("client_id 없이 client_assertion만 담은 요청도 "+host+" 표기의 redirect_uri를 127.0.0.1 표기로 바꾼다", func(t *testing.T) {
			assertion := assertionFor(`{"sub":"` + docURL + `"}`)
			body := form("code", "c", "client_assertion", assertion, "redirect_uri", "http://"+host+":5000/cb")
			got, _ := url.ParseQuery(string(service.TokenBody(t.Context(), []byte(body))))
			assert.Equal(t, url.Values{"code": {"c"}, "client_assertion": {assertion}, "redirect_uri": {"http://127.0.0.1:5000/cb"}}, got)
		})
	}
	for name, body := range map[string]string{
		"client_id가 둘이고 client_assertion도 있는 본문": form("client_id", docURL, "client_id", docURL,
			"client_assertion", assertionFor(`{"sub":"`+docURL+`"}`), "redirect_uri", "http://localhost:5000/cb"),
		"sub가 https 주소가 아닌 client_assertion": form("client_assertion", assertionFor(`{"sub":"c1"}`), "redirect_uri", "http://localhost:5000/cb"),
		"127.0.0.1 표기의 redirect_uri":         form("client_id", docURL, "redirect_uri", "http://127.0.0.1:5000/cb"),
		"https redirect_uri":                 form("client_id", docURL, "redirect_uri", "https://app.example.com/cb"),
		"https 주소가 아닌 client_id":             form("client_id", "c1", "redirect_uri", "http://localhost:5000/cb"),
		"client_id가 둘인 본문":                   form("client_id", docURL, "client_id", docURL, "redirect_uri", "http://localhost:5000/cb"),
		"redirect_uri가 둘인 본문":                form("client_id", docURL, "redirect_uri", "http://localhost:5000/cb", "redirect_uri", "http://localhost:5000/cb"),
		"redirect_uri가 없는 갱신 요청":             form("grant_type", "refresh_token", "client_id", docURL, "refresh_token", "r"),
		"읽을 수 없는 본문":                         "client_id=" + url.QueryEscape(docURL) + "&redirect_uri=http%3A%2F%2Flocalhost%2Fcb&%zz",
	} {
		t.Run(name+"는 바꾸지 않는다", func(t *testing.T) {
			assert.Equal(t, body, string(service.TokenBody(t.Context(), []byte(body))))
		})
	}
}

// assertionFor는 payload를 담은 client_assertion이다. 서명은 맞지 않는다.
func assertionFor(payload string) string {
	return "e30." + base64.RawURLEncoding.EncodeToString([]byte(payload)) + ".c2ln"
}

// refreshBody는 docURL 클라이언트의 갱신 요청 본문이다.
func refreshBody() string {
	return url.Values{"grant_type": {"refresh_token"}, "refresh_token": {"r"}, "client_id": {docURL}}.Encode()
}

// registeredEnv는 keyDocument로 Hydra 클라이언트를 만든 뒤 문서를 기억하지 않는 새 Service를 띄운 env다.
func registeredEnv(t *testing.T) *env {
	t.Helper()
	e := newKeyEnv(t)
	_, err := e.service.Authorize(t.Context(), keyPath)
	require.NoError(t, err)
	e.service = restarted(t, e)
	e.hydra.took()
	return e
}

func TestTokenBodyRefresh(t *testing.T) {
	assertion := url.Values{"grant_type": {"refresh_token"}, "refresh_token": {"r"},
		"client_assertion": {assertionFor(`{"iss":"` + docURL + `","sub":"` + docURL + `"}`)}}.Encode()
	for name, body := range map[string]string{"client_id를 담은": refreshBody(), "client_assertion만 담은": assertion} {
		t.Run(name+" 갱신 요청은 바뀐 문서의 jwks_uri로 Hydra 클라이언트를 바꾸고 본문을 그대로 넘긴다", func(t *testing.T) {
			e := registeredEnv(t)
			e.doc.set(200, keyDocument(keysURL+"2"), "max-age=300")
			assert.Equal(t, body, string(e.service.TokenBody(t.Context(), []byte(body))))
			assert.Equal(t, hydraKeysURL+"2", e.hydra.stored()["jwks_uri"])
		})
	}
	t.Run("문서를 기억하는 동안의 토큰 요청은 문서를 다시 가져오지 않고 Hydra도 부르지 않는다", func(t *testing.T) {
		e := registeredEnv(t)
		e.service.TokenBody(t.Context(), []byte(refreshBody()))
		fetched := e.doc.count()
		e.hydra.took()
		e.service.TokenBody(t.Context(), []byte(refreshBody()))
		assert.Equal(t, fetched, e.doc.count())
		assert.Empty(t, e.hydra.took())
	})
	t.Run("Hydra에 없는 클라이언트의 토큰 요청은 문서를 가져오지 않고 클라이언트를 만들지 않는다", func(t *testing.T) {
		e := newKeyEnv(t)
		e.service.TokenBody(t.Context(), []byte(refreshBody()))
		assert.Zero(t, e.doc.count())
		assert.Equal(t, []string{"GET " + docURL}, e.hydra.took())
	})
	t.Run("owner가 다른 클라이언트의 토큰 요청은 문서를 가져오지 않는다", func(t *testing.T) {
		e := newKeyEnv(t)
		e.hydra.clients[docURL] = map[string]any{"client_id": docURL, "owner": "operator"}
		e.service.TokenBody(t.Context(), []byte(refreshBody()))
		assert.Zero(t, e.doc.count())
	})
	for name, body := range map[string]string{"404로 답하면": "", "JSON이 아니면": "x"} {
		t.Run("문서 주소가 "+name+" Hydra 클라이언트를 그대로 두고 본문을 넘긴다", func(t *testing.T) {
			e := registeredEnv(t)
			status := 200
			if body == "" {
				status = 404
			}
			e.doc.set(status, body, "")
			assert.Equal(t, refreshBody(), string(e.service.TokenBody(t.Context(), []byte(refreshBody()))))
			assert.Equal(t, hydraKeysURL, e.hydra.stored()["jwks_uri"])
		})
	}
}

func TestTokenBodyUnreadableAssertion(t *testing.T) {
	for name, assertion := range map[string]string{
		"점이 없는": "x", "base64가 아닌": "a.%%.c", "JSON이 아닌": "a." + base64.RawURLEncoding.EncodeToString([]byte("x")) + ".c",
		"sub가 없는": assertionFor(`{}`), "sub가 문자열이 아닌": assertionFor(`{"sub":1}`), "sub가 https 주소가 아닌": assertionFor(`{"sub":"c1"}`),
	} {
		t.Run(name+" client_assertion만 담은 요청은 Hydra를 부르지 않고 그대로 넘긴다", func(t *testing.T) {
			e := newKeyEnv(t)
			body := url.Values{"client_assertion": {assertion}}.Encode()
			assert.Equal(t, body, string(e.service.TokenBody(t.Context(), []byte(body))))
			assert.Empty(t, e.hydra.took())
		})
	}
}

func TestTokenBodyWait(t *testing.T) {
	t.Run("먼저 시작한 인가 요청이 문서를 기다려도 토큰 요청은 자기 시간이 끝나면 넘기고 인가 요청은 이어진다", func(t *testing.T) {
		e := registeredEnv(t)
		e.doc.arrived, e.doc.hold = make(chan struct{}, 1), make(chan struct{})
		authorized := make(chan error, 1)
		go func() {
			_, err := e.service.Authorize(t.Context(), keyPath)
			authorized <- err
		}()
		<-e.doc.arrived
		ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
		defer cancel()
		started := time.Now()
		assert.Equal(t, refreshBody(), string(e.service.TokenBody(ctx, []byte(refreshBody()))))
		assert.Less(t, time.Since(started), time.Second)
		close(e.doc.hold)
		require.NoError(t, <-authorized)
	})
	t.Run("먼저 시작한 토큰 요청의 시간이 끝나도 함께 기다리는 인가 요청은 넘긴다", func(t *testing.T) {
		e := registeredEnv(t)
		e.doc.arrived, e.doc.hold = make(chan struct{}, 1), make(chan struct{})
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan struct{})
		go func() {
			e.service.TokenBody(ctx, []byte(refreshBody()))
			close(done)
		}()
		<-e.doc.arrived
		cancel()
		<-done
		authorized := make(chan error, 1)
		go func() {
			_, err := e.service.Authorize(t.Context(), keyPath)
			authorized <- err
		}()
		close(e.doc.hold)
		require.NoError(t, <-authorized)
	})
}

func TestTokenBodyFailureAge(t *testing.T) {
	e := registeredEnv(t)
	before := e.doc.count()
	e.doc.set(500, "", "")
	for range 3 {
		e.service.TokenBody(t.Context(), []byte(refreshBody()))
	}
	t.Run("문서를 받지 못한 뒤 이어지는 토큰 요청은 문서를 다시 가져오지 않는다", func(t *testing.T) {
		assert.Equal(t, before+1, e.doc.count())
	})
	t.Run("문서를 받지 못한 뒤에도 인가 요청은 문서를 다시 가져오고 그 뒤 토큰 요청은 새 문서를 쓴다", func(t *testing.T) {
		e.doc.set(200, keyDocument(keysURL+"2"), "max-age=300")
		_, err := e.service.Authorize(t.Context(), keyPath)
		require.NoError(t, err)
		assert.Equal(t, hydraKeysURL+"2", e.hydra.stored()["jwks_uri"])
	})
}
