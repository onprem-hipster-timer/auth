package clientid

import (
	"time"

	"github.com/onprem-hipster-timer/auth/internal/clientid/internal/proxy"
)

// Options는 Fetcher의 설정이다(proxy.Options). 운영에서는 빈 값을 쓴다. 필드는 테스트에서만 정한다.
type Options = proxy.Options

// Document는 가져온 문서다. Body는 응답 본문 그대로이고, MaxAge는 응답 Cache-Control의 max-age다
// (no-store, no-cache가 있거나 max-age가 없으면 0).
type Document struct {
	Body   []byte
	MaxAge time.Duration
}

// Client는 Parse가 문서에서 읽은 클라이언트다. Name은 앞뒤 공백을 뺀 client_name이고 없으면 빈 문자열이다.
// GrantTypes는 authorization_code와 refresh_token 중 문서에 있는 것이 이 순서로 있다.
type Client struct {
	ID           string
	Name         string
	GrantTypes   []string
	RedirectURIs []RedirectURI
	// PostLogoutRedirectURIs는 로그아웃을 마친 브라우저가 돌아갈 수 있는 https 주소다
	PostLogoutRedirectURIs []string
	Auth                   Auth
}

// Auth는 클라이언트가 토큰 엔드포인트에서 자신을 인증하는 방식이다. Method는 AuthNone이나 AuthPrivateKeyJWT다. KeysURI(jwks_uri)와
// SigningAlg(token_endpoint_auth_signing_alg, 없으면 빈 문자열)는 AuthPrivateKeyJWT일 때만 있다.
type Auth struct {
	Method     string
	KeysURI    string
	SigningAlg string
}

// RedirectURI는 문서의 redirect_uris 항목이다. URI는 문서의 글자 그대로이고, Loopback은 루프백 http 주소인지다.
type RedirectURI struct {
	URI      string
	Loopback bool
}

// smokescreenConfig는 Smokescreen의 설정 파일(--config-file)에 쓰는 값이다(ProxyConfig).
type smokescreenConfig struct {
	IP                          string   `json:"ip"`
	Port                        int      `json:"port"`
	ConnectTimeout              string   `json:"connect_timeout"`
	MaxConcurrentConnectTunnels int      `json:"max_concurrent_connect_tunnels"`
	ResolverAddresses           []string `json:"resolver_addresses,omitempty"`
	DenyRanges                  []string `json:"deny_ranges"`
}
