// Package clientconfig는 client_id가 https 주소인 클라이언트에 적용하는 운영자 설정이다. policy 서비스, 인가 서비스, 설정
// 생성(cmd/policy config)이 함께 읽는다.
package clientconfig

import (
	"errors"
	"fmt"
	"iter"
	"net/url"
	"slices"
	"strings"

	"github.com/onprem-hipster-timer/auth/internal/clientid/internal/doh"
	"github.com/onprem-hipster-timer/auth/internal/clientid/internal/urlshape"
	"github.com/onprem-hipster-timer/auth/internal/config/envvar"
)

// OfflineScope는 client_id가 https 주소인 클라이언트가 리프레시 토큰을 받으려고 요청하는 scope다. Hydra는 허용한 scope에
// offline_access나 offline이 있을 때만 리프레시 토큰을 발급한다.
const OfflineScope = "offline_access"

// ReservedScopes는 ReadScope, WriteScope, OptInScopes로 쓸 수 없는 scope다. Hydra가 따로 다루는 scope다.
var ReservedScopes = []string{OfflineScope, "offline", "openid"}

// Settings는 client_id가 https 주소인 클라이언트에 적용하는 운영자 설정이다. policy 서비스와 인가 서비스가 함께 읽는다.
type Settings struct {
	// Trusted는 인가 화면이 이름을 보여 주는 클라이언트의 client_id다. 글자 그대로 같은 client_id만 맞는다
	Trusted []string
	// ReadScope, WriteScope는 클라이언트가 요청할 수 있는 읽기, 쓰기 scope다
	ReadScope, WriteScope string
	// OptInScopes는 클라이언트가 요청할 수 있고 사용자가 인가 화면에서 하나씩 켰을 때만 주는 scope다
	OptInScopes []string
	// Resources는 클라이언트가 인가 요청의 resource로 지정할 수 있는 값이다. Hydra 클라이언트의 audience가 된다
	Resources []string
	// Issuer는 이 서버의 issuer다. FromEnv는 채우지 않는다
	Issuer string
}

// FromEnv는 envvar.ClientIDMetadataTrustedClients, ClientIDMetadataReadScope, ClientIDMetadataWriteScope,
// ClientIDMetadataOptInScopes, ClientIDMetadataResources를 읽는다.
// ClientIDMetadataResolver, ClientIDMetadataNewDomainResolver는 비어 있거나 사용자 정보와 프래그먼트가 없는 https 주소인지만
// 검사한다. 값을 사용할 수 없으면 이유를 한 줄로 적은 오류를 반환한다.
func FromEnv() (Settings, error) {
	for _, v := range []envvar.Var{envvar.ClientIDMetadataResolver, envvar.ClientIDMetadataNewDomainResolver} {
		if raw := v.Value(); raw != "" {
			if err := doh.CheckURL(raw); err != nil {
				return Settings{}, fmt.Errorf("%s를 읽을 수 없음: %w", v.Name, err)
			}
		}
	}
	s := Settings{
		ReadScope:  envvar.ClientIDMetadataReadScope.Value(),
		WriteScope: envvar.ClientIDMetadataWriteScope.Value(),
	}
	for item := range items(envvar.ClientIDMetadataTrustedClients) {
		if err := urlshape.Check(item); err != nil {
			return Settings{}, fmt.Errorf("%s의 항목 %q를 client_id로 쓸 수 없음: %w",
				envvar.ClientIDMetadataTrustedClients.Name, item, err)
		}
		s.Trusted = append(s.Trusted, item)
	}
	for item := range items(envvar.ClientIDMetadataResources) {
		if err := checkResource(item); err != nil {
			return Settings{}, fmt.Errorf("%s의 항목 %q를 resource로 쓸 수 없음: %w",
				envvar.ClientIDMetadataResources.Name, item, err)
		}
		s.Resources = append(s.Resources, item)
	}
	for _, v := range []envvar.Var{envvar.ClientIDMetadataReadScope, envvar.ClientIDMetadataWriteScope} {
		if err := checkScope(v.Value()); err != nil {
			return Settings{}, fmt.Errorf("%s를 읽을 수 없음: %w", v.Name, err)
		}
	}
	if s.ReadScope == s.WriteScope {
		return Settings{}, fmt.Errorf("%s와 %s가 같음",
			envvar.ClientIDMetadataReadScope.Name, envvar.ClientIDMetadataWriteScope.Name)
	}
	optIn, err := optInScopes(s)
	if err != nil {
		return Settings{}, err
	}
	s.OptInScopes = optIn
	return s, nil
}

// optInScopes는 envvar.ClientIDMetadataOptInScopes의 scope다. 값이 없으면 nil이다. s의 읽기, 쓰기 scope와 같거나 두 번 적은
// 항목이 있으면 err다.
func optInScopes(s Settings) ([]string, error) {
	var out []string
	for item := range items(envvar.ClientIDMetadataOptInScopes) {
		if err := checkScope(item); err != nil {
			return nil, fmt.Errorf("%s의 항목 %q를 scope로 쓸 수 없음: %w", envvar.ClientIDMetadataOptInScopes.Name, item, err)
		}
		if item == s.ReadScope || item == s.WriteScope || slices.Contains(out, item) {
			return nil, fmt.Errorf("%s의 항목 %q가 읽기, 쓰기 scope나 앞의 항목과 같음",
				envvar.ClientIDMetadataOptInScopes.Name, item)
		}
		out = append(out, item)
	}
	return out, nil
}

// items는 v의 값을 쉼표로 나누고 앞뒤 공백을 뺀 항목이다. 값이 없으면 항목이 없다.
func items(v envvar.Var) iter.Seq[string] {
	return func(yield func(string) bool) {
		raw := v.Value()
		if raw == "" {
			return
		}
		for item := range strings.SplitSeq(raw, ",") {
			if !yield(strings.TrimSpace(item)) {
				return
			}
		}
	}
}

// Default는 환경 변수의 기본값으로 만든 Settings다. 믿는 클라이언트가 없다.
func Default() Settings {
	return Settings{
		ReadScope: envvar.ClientIDMetadataReadScope.Default, WriteScope: envvar.ClientIDMetadataWriteScope.Default,
	}
}

// checkScope는 scope가 RFC 6749 3.3절의 scope-token이고 ReservedScopes가 아니면 nil이다.
func checkScope(scope string) error {
	if scope == "" {
		return errors.New("빈 값")
	}
	for i := range len(scope) {
		if c := scope[i]; c < 0x21 || c > 0x7e || c == '"' || c == '\\' {
			return errors.New("scope 이름으로 쓸 수 없는 글자가 있음")
		}
	}
	if slices.Contains(ReservedScopes, scope) {
		return errors.New(scope + "는 쓸 수 없음")
	}
	return nil
}

// checkResource는 resource가 프래그먼트 없는 https 절대 주소이면 nil이다(RFC 8707 2절).
func checkResource(resource string) error {
	u, err := url.Parse(resource)
	switch {
	case err != nil:
		return err
	case u.Scheme != "https" || u.Host == "":
		return errors.New("https 절대 주소가 아님")
	case strings.Contains(resource, "#"):
		return errors.New("프래그먼트가 있음")
	}
	return nil
}

// IsTrusted는 clientID가 Trusted에 있는지다.
func (s Settings) IsTrusted(clientID string) bool { return slices.Contains(s.Trusted, clientID) }

// IsOwnIdentifier는 clientID가 Issuer나 Resources의 값과 글자 그대로 같은지다.
func (s Settings) IsOwnIdentifier(clientID string) bool {
	return clientID == s.Issuer || slices.Contains(s.Resources, clientID)
}

// ResourceScopes는 ReadScope, WriteScope, OptInScopes다.
func (s Settings) ResourceScopes() []string {
	return append([]string{s.ReadScope, s.WriteScope}, s.OptInScopes...)
}

// Scope는 client_id가 https 주소인 클라이언트가 요청할 수 있는 scope다. ResourceScopes 뒤에 ReservedScopes다.
func (s Settings) Scope() []string { return append(s.ResourceScopes(), ReservedScopes...) }
