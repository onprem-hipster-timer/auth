package kratosconfig

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strconv"
	"time"
	"unicode/utf8"

	"github.com/onprem-hipster-timer/auth/internal/layout"
	"github.com/onprem-hipster-timer/auth/internal/policy"
)

// API 토큰의 tokenizer template 이름과 서명 키 세트 이름. 키 세트는 deploy/compose.yaml의 hydra-keys가 Hydra에 생성하고,
// deploy/hydra/hydra.yml의 webfinger.jwks.broadcast_keys가 Hydra의 JWKS에 공개 키를 게시한다.
const (
	APITokenTemplate = "api"
	SigningKeySet    = "app.api-token"
)

// APITokenJWKSURL은 Kratos가 API 토큰의 서명 키를 읽는 Hydra 관리 API 주소다.
var APITokenJWKSURL = "http://" + net.JoinHostPort(layout.HydraAdminHost, strconv.Itoa(layout.HydraAdminPort)) +
	"/admin/keys/" + SigningKeySet

// APIToken은 세션을 JWT로 변환하는 tokenizer template 설정이다. Audience가 비어 있으면 template을 추가하지 않는다.
type APIToken struct {
	// Issuer는 iss다. Hydra의 issuer(AUTH_PUBLIC_URL 뒤에 /)와 같다
	Issuer string
	// Audience는 aud다
	Audience string
	// TTL은 유효 시간이다(1초의 정수배)
	TTL time.Duration
}

// APITokenFromEnv는 API 토큰 환경 변수(policy.ConfigEnvVars)를 읽는다. API_TOKEN_AUDIENCE가 비어 있으면 빈 APIToken이다.
// 값을 사용할 수 없으면 이유를 한 줄로 적은 오류를 반환한다.
func APITokenFromEnv() (APIToken, error) {
	audience := policy.APITokenAudienceEnv.Value()
	if audience == "" {
		return APIToken{}, nil
	}
	if !utf8.ValidString(audience) {
		return APIToken{}, errors.New(policy.APITokenAudienceEnv.Name + "가 UTF-8 문자열이 아님")
	}
	publicURL := policy.AuthPublicURLEnv.Value()
	if publicURL == "" {
		return APIToken{}, fmt.Errorf("%s를 설정하면 %s가 필요함", policy.APITokenAudienceEnv.Name, policy.AuthPublicURLEnv.Name)
	}
	ttl := policy.APITokenTTLEnv.Value()
	if ttl == "" {
		ttl = policy.APITokenTTLEnv.Default
	}
	d, err := time.ParseDuration(ttl)
	if err != nil || d <= 0 || d%time.Second != 0 {
		return APIToken{}, fmt.Errorf("%s가 1초의 정수배인 양수 시간이 아님: %q", policy.APITokenTTLEnv.Name, ttl)
	}
	return APIToken{Issuer: publicURL + "/", Audience: audience, TTL: d}, nil
}

// claimsMapper는 API 토큰의 claims를 만드는 Jsonnet이다. %s 자리에 iss와 aud를 담은 JSON 객체를 넣는다.
// sub(identity id), sid, iat, nbf, exp, jti는 Kratos가 설정한다. email은 traits.email이 있는 identity에만 넣는다.
const claimsMapper = `local settings = %s;
local identity = std.extVar('session').identity;
local traits = identity.traits;
local email = if 'email' in traits then traits.email else null;
local addresses = if 'verifiable_addresses' in identity then identity.verifiable_addresses else [];
local verified = [
  a
  for a in addresses
  if a.via == 'email' && a.verified && email != null && std.asciiLower(a.value) == std.asciiLower(email)
];

{
  claims: {
    iss: settings.iss,
    aud: settings.aud,
    schema_id: identity.schema_id,
    [if email != null then 'email' else null]: email,
    email_verified: std.length(verified) > 0,
    [if 'name' in traits then 'name' else null]: traits.name,
  },
}
`

// ClaimsMapper는 t의 claims mapper(Jsonnet)다. iss와 aud는 JSON 문자열로 넣는다(Jsonnet은 JSON 문자열을 그대로 읽는다).
func ClaimsMapper(t APIToken) (string, error) {
	settings, err := json.Marshal(map[string]string{"iss": t.Issuer, "aud": t.Audience})
	if err != nil {
		return "", err
	}
	return fmt.Sprintf(claimsMapper, settings), nil
}

// tokenizer는 t의 session.whoami.tokenizer 설정이다. t.Audience가 비어 있으면 nil이다.
func tokenizer(t APIToken) (map[string]any, error) {
	if t.Audience == "" {
		return nil, nil
	}
	if t.TTL <= 0 || t.TTL%time.Second != 0 {
		return nil, errors.New("API 토큰의 유효 시간이 1초의 정수배인 양수가 아님")
	}
	mapper, err := ClaimsMapper(t)
	if err != nil {
		return nil, err
	}
	return map[string]any{"templates": map[string]any{
		APITokenTemplate: map[string]any{
			"ttl":               strconv.FormatInt(int64(t.TTL/time.Second), 10) + "s",
			"jwks_url":          APITokenJWKSURL,
			"claims_mapper_url": "base64://" + base64.StdEncoding.EncodeToString([]byte(mapper)),
		},
	}}, nil
}
