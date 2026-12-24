package oauthflow_test

import (
	"encoding/json"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig"
)

// keysRoute는 Envoy 설정에서 클라이언트 정보 리스너가 요청을 전달하는 방법이다.
type keysRoute struct {
	match, host, path, target *regexp.Regexp
}

// newKeysRoute는 envoyconfig가 만든 설정에서 클라이언트 정보 리스너의 정규 표현식을 읽는다. match는 쿼리를 뺀 경로, host와 path는 전달하는
// Host와 경로, target은 프록시에 요청하는 CONNECT 대상을 정한다.
func newKeysRoute(t *testing.T) keysRoute {
	t.Helper()
	out, err := envoyconfig.Render(envoyconfig.Settings{ClientIDMetadata: true, ClientMetadataProxy: "127.0.0.1:4750"})
	require.NoError(t, err)
	var config any
	require.NoError(t, json.Unmarshal(out, &config))
	var listener any
	for _, l := range at[[]any](t, config, "staticResources", "listeners") {
		if at[string](t, l, "name") == "client_metadata" {
			listener = l
		}
	}
	require.NotNil(t, listener)
	filter := at[[]any](t, at[[]any](t, listener, "filterChains")[0], "filters")[0]
	host := at[[]any](t, filter, "typedConfig", "routeConfig", "virtualHosts")[0]
	route := at[[]any](t, host, "routes")[1]
	r := keysRoute{
		match: regexp.MustCompile("^(?:" + at[string](t, route, "match", "safeRegex", "regex") + ")$"),
		host:  regexp.MustCompile(at[string](t, route, "route", "hostRewritePathRegex", "pattern", "regex")),
		path:  regexp.MustCompile(at[string](t, route, "route", "regexRewrite", "pattern", "regex")),
	}
	for _, f := range at[[]any](t, filter, "typedConfig", "httpFilters") {
		if at[string](t, f, "name") == "client_metadata_host" {
			rule := at[[]any](t, f, "typedConfig", "requestRules")[0]
			r.target = regexp.MustCompile(at[string](t, rule, "onHeaderPresent", "regexValueRewrite", "pattern", "regex"))
		}
	}
	require.NotNil(t, r.target)
	return r
}

// at은 v에서 keys를 차례로 따라간 값이다.
func at[T any](t *testing.T, v any, keys ...string) T {
	t.Helper()
	for _, key := range keys {
		v = v.(map[string]any)[key]
	}
	out, ok := v.(T)
	require.True(t, ok, "%v의 값이 %T임", keys, v)
	return out
}

// upstream은 클라이언트 정보 리스너가 요청 주소 uri를 전달하는 CONNECT 대상, Host, 경로와 쿼리다. Hydra처럼 uri를 구문 분석해 요청 줄에 적는다.
func (r keysRoute) upstream(t *testing.T, uri string) (target, host, path string) {
	t.Helper()
	u, err := url.Parse(uri)
	require.NoError(t, err)
	require.Equal(t, "http://127.0.0.1:8083", u.Scheme+"://"+u.Host)
	received := u.RequestURI()
	bare, query, hasQuery := strings.Cut(received, "?")
	require.Regexp(t, r.match, bare)
	path = r.path.ReplaceAllString(bare, "$1")
	if hasQuery {
		path += "?" + query
	}
	return r.target.ReplaceAllString(received, "$1.$2"), r.host.ReplaceAllString(bare, "$1"), path
}

func TestAuthorizeKeysListener(t *testing.T) {
	route := newKeysRoute(t)
	for _, c := range []struct{ name, uri, host, path string }{
		{"경로만 있는", keysURL, keysHost, "/jwks.json"},
		{"쿼리가 있는", "https://" + keysHost + "/jwks?tenant=a&x=/b/c", keysHost, "/jwks?tenant=a&x=/b/c"},
		{"쿼리에 다른 주소가 있는", "https://" + keysHost + "/jwks?u=https://other.example.com:1/x", keysHost, "/jwks?u=https://other.example.com:1/x"},
		{"포트가 있는", "https://" + keysHost + ":8443/jwks.json", keysHost + ":8443", "/jwks.json"},
		{"포트를 443으로 적은", "https://" + keysHost + ":443/jwks.json", keysHost + ":443", "/jwks.json"},
		{"호스트에 대문자가 있는", "https://Keys.Example.COM/Path/JWKS", keysHost, "/Path/JWKS"},
		{"경로가 없는", "https://" + keysHost, keysHost, "/"},
		{"경로가 없고 쿼리가 있는", "https://" + keysHost + "?a=/b", keysHost, "/?a=/b"},
		{"경로가 /인", "https://" + keysHost + "/", keysHost, "/"},
		{"빈 쿼리가 있는", "https://" + keysHost + "/jwks?", keysHost, "/jwks?"},
		{"퍼센트 인코딩이 있는", "https://" + keysHost + "/a%20b/%25/%ED%82%A4", keysHost, "/a%20b/%25/%ED%82%A4"},
		{"경로에 ..이 있는", "https://" + keysHost + "/../other.example.com/x", keysHost, "/../other.example.com/x"},
		{"경로에 %2f와 %2e가 있는", "https://" + keysHost + "/a%2f..%2F%2e%2e/b", keysHost, "/a%2f..%2F%2e%2e/b"},
		{"경로에 @가 있는", "https://" + keysHost + "/@other.example.com/x", keysHost, "/@other.example.com/x"},
		{"경로가 //로 시작하는", "https://" + keysHost + "//other.example.com/x", keysHost, "//other.example.com/x"},
		{"경로에 쉼표와 쌍점이 있는", "https://" + keysHost + "/a,127.0.0.1:1/b", keysHost, "/a,127.0.0.1:1/b"},
		{"받는 가장 긴", "https://" + keysHost + "/" + strings.Repeat("a", 2023), keysHost, "/" + strings.Repeat("a", 2023)},
	} {
		t.Run(c.name+" jwks_uri는 Hydra에 클라이언트 정보 리스너의 주소로 등록되고 같은 호스트, 포트, 경로, 쿼리로 전달되며 CONNECT 대상의 호스트는 점으로 끝난다", func(t *testing.T) {
			e := newEnv(t, callback)
			e.doc.set(200, keyDocument(c.uri), "max-age=300")
			_, err := e.service.Authorize(t.Context(), keyPath)
			require.NoError(t, err)
			registered, _ := e.hydra.stored()["jwks_uri"].(string)
			target, host, path := route.upstream(t, registered)
			name, port, hasPort := strings.Cut(c.host, ":")
			want := name + "."
			if hasPort {
				want += ":" + port
			}
			assert.Equal(t, want, target)
			assert.Equal(t, c.host, host)
			assert.Equal(t, c.path, path)
		})
	}
}
