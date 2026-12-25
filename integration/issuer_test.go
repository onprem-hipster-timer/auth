//go:build integration

package integration

import (
	"encoding/json"
	"html"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// hydraURL은 Envoy를 거치지 않는 Hydra 공개 API의 주소다.
var hydraURL = "http://127.0.0.1:" + strconv.Itoa(layout.HydraPort)

// paramsOf는 Location location의 응답 값이다. 프래그먼트가 있으면 프래그먼트, 없으면 쿼리 문자열에서 읽는다.
func paramsOf(t *testing.T, location string) url.Values {
	t.Helper()
	u, err := url.Parse(location)
	require.NoError(t, err, "Location %q", location)
	raw := u.RawQuery
	if u.Fragment != "" {
		raw = u.Fragment
	}
	values, err := url.ParseQuery(raw)
	require.NoError(t, err, "Location %q", location)
	return values
}

// startIssuerTest는 policy 서비스와 인가 서비스를 띄우고 discovery의 issuer, skip_consent 클라이언트의 인가 요청, 회원의 이메일을
// 반환한다. issuer는 policy 서비스가 더하는 testIssuer와 같아야 한다.
func startIssuerTest(t *testing.T) (issuer string, a authorization, email string) {
	t.Helper()
	startKratosPolicy(t)
	waitForHydra(t)
	issuer, _ = discovery(t)
	require.Equal(t, testIssuer, issuer, "discovery의 issuer")
	email, _ = newNamedMember(t, "회원")
	return issuer, newAuthorization(t, true), email
}

func TestEnvoyWithHydraIssuer(t *testing.T) {
	issuer, a, email := startIssuerTest(t)

	t.Run("로그인 화면과 인가 서비스로 가는 주소에는 iss가 없고, 클라이언트로 가는 코드 응답에는 쿼리 끝에 discovery의 issuer가 iss로 있다", func(t *testing.T) {
		b := newBrowser(t)
		login, _ := a.loginChallenge(t, b)
		require.NotContains(t, paramsOf(t, login), "iss", "로그인 화면 주소 %q", login)
		consent := a.consentLocation(t, b, email, nil)
		require.NotContains(t, paramsOf(t, consent), "iss", "인가 서비스 주소 %q", consent)
		location := redirected(t, b, redirected(t, b, consent))
		require.True(t, strings.HasPrefix(location, hydraCallback+"?code="), "Location %q", location)
		require.True(t, strings.HasSuffix(location, "&iss="+url.QueryEscape(issuer)), "Location %q", location)
		require.Equal(t, []string{issuer}, paramsOf(t, location)["iss"])
	})
	t.Run("response_mode fragment의 코드 응답에는 프래그먼트에 iss가 있다", func(t *testing.T) {
		f := a
		f.responseMode = "fragment"
		b := newBrowser(t)
		location := redirected(t, b, redirected(t, b, f.consentLocation(t, b, email, nil)))
		require.True(t, strings.HasPrefix(location, hydraCallback+"#code="), "Location %q", location)
		require.Equal(t, []string{issuer}, paramsOf(t, location)["iss"])
	})
	t.Run("response_mode form_post의 코드 응답 HTML에는 iss 입력이 하나 있다", func(t *testing.T) {
		f := a
		f.responseMode = "form_post"
		b := newBrowser(t)
		resp := b.do(t, "GET", redirected(t, b, f.consentLocation(t, b, email, nil)), nil, "")
		require.Equal(t, 200, resp.status, "응답 %s", resp.body)
		require.Contains(t, resp.body, `name="code"`)
		require.Contains(t, resp.body, `<input type="hidden" name="iss" value="`+html.EscapeString(issuer)+`"/>`)
		require.Equal(t, 1, strings.Count(resp.body, `name="iss"`))
	})
}

func TestEnvoyWithHydraIssuerErrors(t *testing.T) {
	issuer, a, _ := startIssuerTest(t)

	t.Run("클라이언트로 가는 오류 응답에는 iss가 있다", func(t *testing.T) {
		bad := a
		bad.scope = "openid admin"
		for _, mode := range []string{"", "fragment"} {
			bad.responseMode = mode
			location := redirected(t, newBrowser(t), bad.url())
			params := paramsOf(t, location)
			require.True(t, strings.HasPrefix(location, hydraCallback), "Location %q", location)
			require.Equal(t, "invalid_scope", params.Get("error"), "Location %q", location)
			require.Equal(t, []string{issuer}, params["iss"], "Location %q", location)
		}
	})
	t.Run("끝에 슬래시를 붙이거나 슬래시를 겹쳐 쓰거나 퍼센트 인코딩한 인가 엔드포인트 경로의 오류 응답에도 iss가 있다", func(t *testing.T) {
		bad := a
		bad.scope = "openid admin"
		for _, path := range []string{"/oauth2/auth/", "/oauth2/aut%68", "/oauth2/%61uth/", "//oauth2/auth", "/oauth2//auth"} {
			address := strings.Replace(bad.url(), "/oauth2/auth?", path+"?", 1)
			location := redirected(t, newBrowser(t), address)
			require.Equal(t, []string{issuer}, paramsOf(t, location)["iss"], "%s Location %q", path, location)
		}
	})
	t.Run("인가 엔드포인트 경로 끝에 퍼센트 인코딩한 슬래시를 붙인 요청은 Envoy가 본문 없는 400으로 응답한다", func(t *testing.T) {
		for _, escaped := range escapedSlashes {
			resp := newBrowser(t).do(t, "GET", strings.Replace(a.url(), "/oauth2/auth?", "/oauth2/auth"+escaped+"?", 1), nil, "")
			requireRefusedPath(t, resp)
		}
	})
	t.Run("인가 엔드포인트 경로를 다르게 적은 요청의 응답이 클라이언트로 가면 iss가 있다", func(t *testing.T) {
		bad := a
		bad.scope = "openid admin"
		for _, path := range []string{
			"/oauth2/auth%252F", "/oauth2/auth;x", "/oauth2/auth%3B", "/oauth2/auth%20", "/oauth2/auth%09", "/oauth2/auth%00",
			"/oauth2/auth.", "/oauth2/auth%3F", "/oauth2/auth%23", "/oauth2/auth/.", "/oauth2/auth/%2e", "/OAUTH2/AUTH",
			"/oauth2/Auth", "/oauth2/auth%2e%2e/auth",
		} {
			resp := newBrowser(t).do(t, "GET", strings.Replace(bad.url(), "/oauth2/auth?", path+"?", 1), nil, "")
			require.NoError(t, resp.err, path)
			location := resp.header.Get("Location")
			if strings.HasPrefix(location, hydraCallback) {
				require.Equal(t, []string{issuer}, paramsOf(t, location)["iss"], "%s Location %q", path, location)
			}
		}
	})
	t.Run("redirect_uri가 등록되지 않은 요청은 Hydra의 오류 화면으로 가고 iss가 없다", func(t *testing.T) {
		address := strings.Replace(a.url(), url.QueryEscape(hydraCallback), url.QueryEscape("http://127.0.0.1:9/other"), 1)
		location := redirected(t, newBrowser(t), address)
		require.True(t, strings.HasPrefix(location, envoyURL+"/oauth2/fallbacks/error?"), "Location %q", location)
		require.NotContains(t, paramsOf(t, location), "iss", "Location %q", location)
	})
}

func TestEnvoyWithHydraDiscovery(t *testing.T) {
	startHydraPolicy(t)
	waitForHydra(t)
	for _, path := range append(layout.DiscoveryPaths, layout.DiscoveryPaths[0]+"/", "/"+layout.DiscoveryPaths[0]) {
		t.Run(path+"는 Hydra의 문서에서 기기 인가와 credentials 필드를 빼고 끝에 authorization_response_iss_parameter_supported: true를 더해 Content-Length 없이 응답한다", func(t *testing.T) {
			direct := get(t, hydraURL+path, nil)
			require.Equal(t, 200, direct.StatusCode)
			for _, header := range []http.Header{nil, {"Accept-Encoding": {"gzip, br"}}} {
				resp := get(t, envoyURL+path, header)
				require.Equal(t, 200, resp.StatusCode)
				require.Empty(t, resp.Header.Get("Content-Encoding"))
				require.Equal(t, direct.Header.Get("Cache-Control"), resp.Header.Get("Cache-Control"))
				require.Equal(t, forwardedDocument(t, direct.body)+`,"authorization_response_iss_parameter_supported":true}`+"\n", resp.body)
				require.Empty(t, resp.Header.Get("Content-Length"))
			}
		})
	}
}

// forwardedDocument는 Hydra의 discovery 문서 body에서 기기 인가 주소와 문서 끝의 credentials 필드 둘을 빼고 닫는 괄호를 뗀 것이다.
// body에 그 필드가 없으면 실패한다.
func forwardedDocument(t *testing.T, body string) string {
	t.Helper()
	device := `"device_authorization_endpoint":"` + envoyURL + `/oauth2/device/auth",`
	require.Equal(t, 1, strings.Count(body, device), "Hydra의 문서 %q", body)
	kept, credentials, found := strings.Cut(strings.Replace(body, device, "", 1), `,"credentials_endpoint_draft_00":`)
	require.True(t, found, "Hydra의 문서 %q", body)
	var removed map[string]any
	require.NoError(t, json.Unmarshal([]byte(`{"credentials_endpoint_draft_00":`+credentials), &removed))
	require.Len(t, removed, 2)
	require.Contains(t, removed, "credentials_supported_draft_00")
	return kept
}

// fetched는 get의 응답과 본문이다.
type fetched struct {
	*http.Response
	body string
}

// get은 address에 header로 GET 요청한 응답이다. 압축을 풀지 않고 본문을 그대로 읽는다.
func get(t *testing.T, address string, header http.Header) fetched {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), "GET", address, nil)
	require.NoError(t, err)
	for k, v := range header {
		req.Header[k] = v
	}
	resp, err := (&http.Client{Transport: &http.Transport{DisableCompression: true}}).Do(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	return fetched{resp, string(data)}
}
