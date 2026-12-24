// Package hydraconfig는 deploy/hydra/hydra.yml 뒤에 읽는 Hydra 추가 설정을 만든다. policy 이미지(cmd/policy config)가 만들어
// Hydra와 공유하는 볼륨에 쓴다. 추가 설정은 policy 서비스와 인가 서비스가 기대는 설정을 담는다. Hydra는 뒤에 읽은 파일의 값으로
// 앞 파일의 같은 키를 바꾸고 목록은 통째로 바꾸므로, hydra.yml에서 이 키를 바꿔도 적용되지 않는다.
package hydraconfig

import (
	"encoding/json"
	"net"
	"strconv"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// ComposeEnvironment는 deploy/compose.yaml의 hydra 서비스가 environment로 넣는 Hydra 변수 이름이다.
var ComposeEnvironment = []string{
	"DSN",
	"URLS_SELF_ISSUER",
	"SECRETS_SYSTEM",
	"URLS_LOGIN",
	"URLS_CONSENT",
	"URLS_LOGOUT",
	"URLS_POST_LOGOUT_REDIRECT",
	"TTL_ACCESS_TOKEN",
	"TTL_ID_TOKEN",
	"TTL_REFRESH_TOKEN",
}

// EnvironmentKeys는 ComposeEnvironment의 변수마다 같은 설정을 가리키는 Hydra 설정 키다. config는 deploy/compose.yaml이 environment로
// 넣는 값을 이 키에 둔 환경 파일(/config/hydra-environment.json)도 쓰고, deploy/kubernetes의 Hydra는 그 파일을 읽는다.
var EnvironmentKeys = map[string]string{ //nolint:gosec // 변수 이름과 설정 키이고 비밀 값이 아니다
	"DSN":                       "dsn",
	"URLS_SELF_ISSUER":          "urls.self.issuer",
	"SECRETS_SYSTEM":            "secrets.system",
	"URLS_LOGIN":                "urls.login",
	"URLS_CONSENT":              "urls.consent",
	"URLS_LOGOUT":               "urls.logout",
	"URLS_POST_LOGOUT_REDIRECT": "urls.post_logout_redirect",
	"TTL_ACCESS_TOKEN":          "ttl.access_token",
	"TTL_ID_TOKEN":              "ttl.id_token",
	"TTL_REFRESH_TOKEN":         "ttl.refresh_token",
}

// refreshHookURL은 Hydra가 리프레시 토큰으로 토큰을 갱신할 때마다 POST하는 인가 서비스의 주소다.
var refreshHookURL = "http://" + net.JoinHostPort(layout.ConsentHost, strconv.Itoa(layout.ConsentPort)) +
	layout.RefreshHookPath

// kratosAdminURL은 Hydra가 로그아웃을 마칠 때 Kratos 세션을 끝내는 Kratos 관리 API의 주소다.
var kratosAdminURL = "http://" + net.JoinHostPort(layout.KratosAdminHost, strconv.Itoa(layout.KratosAdminPort))

// internalURLs는 Hydra가 요청하는 같은 네트워크 네임스페이스의 주소다. *는 경로 세그먼트 하나다.
var internalURLs = []string{refreshHookURL, kratosAdminURL + "/admin/sessions/*"}

// tlsKey와 tlsOff는 리스너의 TLS 설정 키와 TLS를 끈 값이다.
const tlsKey = "tls"

var tlsOff = map[string]any{"enabled": false}

// Render는 Hydra 추가 설정(JSON)이다. claims는 액세스 토큰의 최상위에 넣도록 허용하는 클레임 이름이며 순서대로 적는다.
// scopes는 discovery 문서의 scopes_supported에 더할 scope다. Hydra는 이 목록 앞에 offline_access, offline, openid를 더한다.
// scopes가 있으면(client_id가 https 주소인 클라이언트를 받으면) 모든 클라이언트에 PKCE를 요구하고, Hydra가 사설 주소로
// 요청하지 않게 하며 internalURLs만 예외로 둔다.
func Render(claims, scopes []string) ([]byte, error) {
	if scopes == nil {
		scopes = []string{}
	}
	pkce := map[string]any{"enforced_for_public_clients": true}
	config := map[string]any{
		// Envoy, Kratos, 인가 서비스는 두 API를 평문 HTTP로 부르므로 TLS를 끈다(serve.tls는 두 API의 기본값)
		"serve": map[string]any{
			// Envoy가 /identity/ 이외의 요청을 전달하는 공개 API
			"public": map[string]any{"host": layout.HydraHost, "port": layout.HydraPort, tlsKey: tlsOff},
			// Kratos가 로그인 요청을, 인가 서비스가 인가 요청을 처리하는 관리 API
			"admin": map[string]any{"host": layout.HydraAdminHost, "port": layout.HydraAdminPort, tlsKey: tlsOff},
			tlsKey:  tlsOff,
		},
		// 로그아웃을 마치면 Hydra가 로그인 때 Kratos가 넘긴 Kratos 세션을 관리 API로 끝낸다
		"urls": map[string]any{"identity_provider": map[string]any{"url": kratosAdminURL}},
		// client_id가 https 주소인 클라이언트가 요청할 수 있는 scope를 discovery 문서에 알린다
		"webfinger": map[string]any{"oidc_discovery": map[string]any{"supported_scope": scopes}},
		// 액세스 토큰을 JWT로 발급한다. 리소스 서버가 Hydra를 호출하지 않고 JWKS로 서명을 확인한다
		"strategies": map[string]any{
			"access_token": "jwt",
			// 허용한 scope를 Hydra의 scp(목록)와 RFC 9068의 scope(공백으로 이은 문자열)에 모두 담아, 리소스 서버가 어느 쪽이든 읽게 한다
			"jwt": map[string]any{"scope_claim": "both"},
		},
		"oauth2": map[string]any{
			// 인가 서비스가 인가 요청 수락의 session.access_token에 담는 클레임을 액세스 토큰의 최상위에 넣는다
			"allowed_top_level_claims": claims,
			// 리프레시 토큰으로 토큰을 갱신할 때마다 인가 서비스에 POST한다. 인가 서비스는 identity가 없으면 갱신을 거부한다
			"refresh_token_hook": refreshHookURL,
			// 공개 클라이언트(token_endpoint_auth_method none)의 인가 요청은 PKCE가 있어야 받는다
			"pkce": pkce,
		},
	}
	if len(scopes) > 0 {
		// client_id가 https 주소인 클라이언트는 private_key_jwt여도 PKCE를 쓴다
		pkce["enforced"] = true
		// Hydra는 private_key_jwt 클라이언트의 키를 클라이언트가 정한 jwks_uri에서 가져온다
		config["clients"] = map[string]any{"http": map[string]any{
			"disallow_private_ip_ranges": true, "private_ip_exception_urls": internalURLs,
		}}
	}
	out, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(out, '\n'), nil
}
