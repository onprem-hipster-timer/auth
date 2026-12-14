// Package urlclient는 client_id가 https 주소여서 policy 서비스가 문서로 Hydra에 만든 클라이언트(owner가 oauthflow.Owner)의
// 인가 요청을 인가 서비스(internal/consent)를 위해 읽는다. 인가 화면이 보여 줄 값(Describe), 수락할 때 줄 scope(GrantScope), 세션이
// 2단계 인증을 거쳤는지(SecondFactorDone)를 정한다. 이 클라이언트에 resource를 요구하는 audience 판정(Audience)은 모든
// 클라이언트의 인가 요청에 쓴다.
package urlclient

import (
	"errors"
	"net/url"
	"slices"

	"github.com/onprem-hipster-timer/auth/internal/clientid"
	"github.com/onprem-hipster-timer/auth/internal/clientid/clientconfig"
	"github.com/onprem-hipster-timer/auth/internal/clientid/oauthflow"
	"github.com/onprem-hipster-timer/auth/internal/ory/hydraapi"
)

// Is는 req의 클라이언트가 client_id가 https 주소여서 policy 서비스가 문서로 Hydra에 만든 클라이언트인지다.
func Is(req *hydraapi.OAuth2ConsentRequest) bool {
	return value(value(req.Client).Owner) == oauthflow.Owner
}

// Describe는 Is인 req의 인가 화면 값이다. redirect URI는 인가 요청 주소(request_url)에서 클라이언트가 보낸 표기로
// 읽는다(oauthflow.ClientRedirectURI). 읽을 수 없으면 err다.
func Describe(req *hydraapi.OAuth2ConsentRequest, settings clientconfig.Settings) (*Description, error) {
	client := value(req.Client)
	id := value(client.ClientId)
	clientURL, err := url.Parse(id)
	if err != nil {
		return nil, err
	}
	redirect, ok := oauthflow.ClientRedirectURI(value(req.RequestUrl))
	if !ok {
		return nil, errors.New("인가 요청 주소의 redirect_uri를 읽을 수 없음")
	}
	redirectURL, err := url.Parse(redirect)
	if err != nil {
		return nil, err
	}
	_, _, loopback := clientid.LoopbackParts(redirect)
	requested := value(req.RequestedScope)
	return &Description{
		Trusted:          settings.IsTrusted(id) && !loopback,
		ClientIDHost:     clientURL.Hostname(),
		DeclaredName:     value(client.ClientName),
		RedirectHost:     redirectURL.Hostname(),
		LoopbackRedirect: loopback,
		NewDomain:        oauthflow.NewDomainOf(value(client.Metadata)),
		ReadRequested:    slices.Contains(requested, settings.ReadScope),
		WriteRequested:   slices.Contains(requested, settings.WriteScope),
		OptInRequested:   Among(settings.OptInScopes, requested),
	}, nil
}

// GrantScope는 req를 수락할 때 줄 scope다. Is가 아닌 req에는 요청한 scope를 그대로 준다. Is인 req에는 요청한 scope 중 읽기
// scope와 clientconfig.OfflineScope, choice.Write이면 쓰기 scope, choice.OptIn에 있는 선택 scope(settings.OptInScopes)만 준다.
func GrantScope(req *hydraapi.OAuth2ConsentRequest, settings clientconfig.Settings, choice Choice) []string {
	requested := slices.Clone(value(req.RequestedScope))
	if requested == nil {
		requested = []string{}
	}
	if !Is(req) {
		return requested
	}
	return slices.DeleteFunc(requested, func(scope string) bool {
		switch scope {
		case settings.ReadScope, clientconfig.OfflineScope:
			return false
		case settings.WriteScope:
			return !choice.Write
		}
		return !slices.Contains(settings.OptInScopes, scope) || !slices.Contains(choice.OptIn, scope)
	})
}

// Among은 scopes 중 list에 있는 것이다. scopes의 순서를 따른다.
func Among(scopes, list []string) []string {
	var out []string
	for _, scope := range scopes {
		if slices.Contains(list, scope) {
			out = append(out, scope)
		}
	}
	return out
}

// GrantsResource는 scope에 clientconfig.OfflineScope 밖의 scope가 있는지다. 없는 수락은 리소스에 쓸 권한이 없는 토큰만 준다.
func GrantsResource(scope []string) bool {
	return slices.ContainsFunc(scope, func(s string) bool { return s != clientconfig.OfflineScope })
}

// value는 p가 가리키는 값이다. p가 nil이면 빈 값이다.
func value[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}
