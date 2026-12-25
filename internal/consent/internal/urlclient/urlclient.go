// Package urlclient는 client_id가 https 주소여서 policy 서비스가 문서로 Hydra에 만든 클라이언트(owner가 oauthflow.Owner)의
// 인가 요청을 인가 서비스(internal/consent)를 위해 읽는다. 인가 화면이 보여 줄 값(Describe), 수락할 때 줄 scope(GrantScope), 세션이
// 2단계 인증을 거쳤는지(SecondFactorDone)를 정한다.
package urlclient

import (
	"errors"
	"net/url"
	"slices"

	"github.com/onprem-hipster-timer/auth/internal/clientid/clientconfig"
	"github.com/onprem-hipster-timer/auth/internal/clientid/oauthflow"
	"github.com/onprem-hipster-timer/auth/internal/clientid/tempclaudecoderedirect"
	"github.com/onprem-hipster-timer/auth/internal/ory/hydraapi"
)

// Is는 req의 클라이언트가 client_id가 https 주소여서 policy 서비스가 문서로 Hydra에 만든 클라이언트인지다.
func Is(req *hydraapi.OAuth2ConsentRequest) bool { return Owns(req.Client) }

// Owns는 client가 client_id가 https 주소여서 policy 서비스가 문서로 Hydra에 만든 클라이언트인지다.
func Owns(client *hydraapi.OAuth2Client) bool {
	return value(value(client).Owner) == oauthflow.Owner
}

// Describe는 Is인 req의 인가 화면 값이다. redirect URI는 인가 요청 주소(request_url)의 redirect_uri를 클라이언트가 보낸 표기로
// 읽은 것이다(tempclaudecoderedirect.ClientRedirectURI). 읽을 수 없으면 err다.
func Describe(req *hydraapi.OAuth2ConsentRequest, settings clientconfig.Settings) (*Description, error) {
	requestURL, err := url.Parse(value(req.RequestUrl))
	if err != nil {
		return nil, err
	}
	redirectURL, err := url.Parse(tempclaudecoderedirect.ClientRedirectURI(requestURL.Query()))
	if err != nil {
		return nil, err
	}
	if redirectURL.Host == "" {
		return nil, errors.New("인가 요청 주소에 redirect_uri가 없음")
	}
	loopback := isLoopback(redirectURL)
	client, err := describeClient(req.Client, settings, loopback)
	if err != nil {
		return nil, err
	}
	requested := value(req.RequestedScope)
	return &Description{
		Client:           client,
		RedirectHost:     redirectURL.Hostname(),
		LoopbackRedirect: loopback,
		NewDomain:        oauthflow.NewDomainOf(value(value(req.Client).Metadata)),
		ReadRequested:    slices.Contains(requested, settings.ReadScope),
		WriteRequested:   slices.Contains(requested, settings.WriteScope),
		OptInRequested:   Among(settings.OptInScopes, requested),
	}, nil
}

// DescribeLogout은 Owns인 client가 시작한 로그아웃 요청의 화면 값이다. 로그아웃 요청에는 redirect URI가 없으므로 client에 등록된
// redirect URI 중 하나라도 루프백 주소이면 Trusted가 false다.
func DescribeLogout(client *hydraapi.OAuth2Client, settings clientconfig.Settings) (Client, error) {
	return describeClient(client, settings, slices.ContainsFunc(value(value(client).RedirectUris), func(uri string) bool {
		u, err := url.Parse(uri)
		return err == nil && isLoopback(u)
	}))
}

// isLoopback은 문서로 만든 클라이언트의 redirect URI u가 루프백 주소인지다. 문서의 http redirect URI는 루프백 주소뿐이다
// (clientid.Parse).
func isLoopback(u *url.URL) bool { return u.Scheme == "http" }

// describeClient는 client를 알리는 값이다. loopback은 redirect URI가 루프백 주소인지다. client_id를 읽을 수 없으면 err다.
func describeClient(client *hydraapi.OAuth2Client, settings clientconfig.Settings, loopback bool) (Client, error) {
	id := value(value(client).ClientId)
	u, err := url.Parse(id)
	if err != nil {
		return Client{}, err
	}
	return Client{
		Trusted:      settings.IsTrusted(id) && !loopback,
		ClientIDHost: u.Hostname(),
		DeclaredName: value(value(client).ClientName),
	}, nil
}

// GrantScope는 req를 수락할 때 줄 scope다. Is가 아닌 req에는 요청한 scope를 그대로 준다. Is인 req에는 요청한 scope 중
// 지금 설정이 허용하는 것(settings.Scope)에서 choice.Write가 아니면 쓰기 scope를, choice.OptIn에 없는 선택 scope
// (settings.OptInScopes)를 빼고 준다.
func GrantScope(req *hydraapi.OAuth2ConsentRequest, settings clientconfig.Settings, choice Choice) []string {
	requested := slices.Clone(value(req.RequestedScope))
	if requested == nil {
		requested = []string{}
	}
	if !Is(req) {
		return requested
	}
	allowed := settings.Scope()
	return slices.DeleteFunc(requested, func(scope string) bool {
		switch {
		case !slices.Contains(allowed, scope):
			return true
		case scope == settings.WriteScope:
			return !choice.Write
		}
		return slices.Contains(settings.OptInScopes, scope) && !slices.Contains(choice.OptIn, scope)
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

// GrantsResource는 scope에 clientconfig.ReservedScopes 밖의 scope가 있는지다. 없는 수락은 리소스에 쓸 권한이 없는 토큰만 준다.
func GrantsResource(scope []string) bool {
	return slices.ContainsFunc(scope, func(s string) bool { return !slices.Contains(clientconfig.ReservedScopes, s) })
}

// value는 p가 가리키는 값이다. p가 nil이면 빈 값이다.
func value[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}
