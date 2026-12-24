package consent

import (
	"cmp"
	"context"
	"errors"
	"io"
	"net/http"

	"github.com/onprem-hipster-timer/auth/internal/apierror"
	"github.com/onprem-hipster-timer/auth/internal/clientid/clientconfig"
	"github.com/onprem-hipster-timer/auth/internal/consent/internal/accessrecord"
	"github.com/onprem-hipster-timer/auth/internal/consent/internal/approvals"
	"github.com/onprem-hipster-timer/auth/internal/consent/internal/identityclaims"
	"github.com/onprem-hipster-timer/auth/internal/consent/internal/urlclient"
	"github.com/onprem-hipster-timer/auth/internal/ory/hydraapi"
	"github.com/onprem-hipster-timer/auth/internal/ory/hydranames"
	"github.com/onprem-hipster-timer/auth/internal/ory/kratosapi"
)

// Requests는 Hydra 관리 API의 인가 요청을 읽고 수락하거나 거부한다(internal/consent/internal/hydra). 수락과 거부는 body를 JSON으로 보내고
// Hydra가 반환한 redirect_to(없으면 빈 값)를 반환한다.
type Requests interface {
	ConsentRequest(ctx context.Context, challenge string) (*hydraapi.OAuth2ConsentRequest, error)
	AcceptConsentRequest(ctx context.Context, challenge string, body any) (string, error)
	RejectConsentRequest(ctx context.Context, challenge string, body any) (string, error)
}

// LogoutRequests는 Hydra 관리 API의 로그아웃 요청을 읽고 수락하거나 거부한다(internal/consent/internal/hydra). 수락은 Hydra가
// 반환한 redirect_to(없으면 빈 값)를 반환한다.
type LogoutRequests interface {
	LogoutRequest(ctx context.Context, challenge string) (*hydraapi.OAuth2LogoutRequest, error)
	AcceptLogoutRequest(ctx context.Context, challenge string) (string, error)
	RejectLogoutRequest(ctx context.Context, challenge string) error
}

// IdentityReader는 Kratos 관리 API에서 identity를 읽는다(internal/consent/internal/kratosadmin). Kratos에 없으면(404) found가 false이고
// err는 nil이다. traits가 객체나 null이 아니면 err다.
type IdentityReader interface {
	Identity(ctx context.Context, id string) (identity *kratosapi.Identity, found bool, err error)
}

// SessionFinder는 X-Session-Token token과 Cookie 헤더 cookie로 찾은 Kratos 세션을 반환한다(internal/ory/whoami). 세션이 없거나
// 쓸 수 없는 세션(2단계 인증을 마치지 않은 세션 포함)이면 nil이다.
type SessionFinder interface {
	Session(ctx context.Context, token, cookie string) (*kratosapi.Session, error)
}

// Service는 인가 요청, 로그아웃 요청과 리프레시 토큰 갱신을 판정한다.
type Service struct {
	// UIURL은 인가 화면이 필요한 인가 요청에서 브라우저를 보낼 화면 주소다. 비어 있으면 그런 인가 요청은 거부한다
	UIURL      string
	Requests   Requests
	Logouts    LogoutRequests
	Identities IdentityReader
	Sessions   SessionFinder
	// Approved는 사용자가 승인한 클라이언트를 읽고 철회한다(layout.ApprovalsPath)
	Approved approvals.Store
	// ClientIDs는 client_id가 https 주소인 클라이언트의 믿는 클라이언트와 읽기, 쓰기, 선택 scope다
	ClientIDs clientconfig.Settings
	// Records는 클라이언트 승인과 철회마다 계정 접근 기록 줄을 쓰는 출력이다(internal/consent/internal/accessrecord). nil이면 쓰지 않는다
	Records io.Writer
}

// rejection은 인가 화면이 필요한 인가 요청을 거부할 때 Hydra에 보내는 OAuth 2.0 오류다(RFC 6749 4.1.2.1).
var rejection = map[string]any{
	"error":             "access_denied",
	"error_description": "The resource owner or authorization server denied the request.",
}

// value는 p가 가리키는 값이다. p가 nil이면 빈 값이다.
func value[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}

// Start는 session(브라우저의 Cookie)의 사용자가 challenge의 인가 요청을 처음 받았을 때 브라우저를 보낼 주소다. 클라이언트에 등록되지 않은 resource가 있으면
// invalid_target으로 거부한(reject) redirect_to다. Hydra가 skip으로 답하거나 클라이언트의 skip_consent가 true이면
// 수락하고(accept), 그 밖에는 UIURL이 있으면 consent_challenge를 붙인 UIURL, 없으면 거부한(reject) redirect_to다.
// client_id가 https 주소인 클라이언트(urlclient.Is)는 skip, skip_consent와 상관없이 언제나 인가 화면을 거친다. session이 subject의
// 세션이 아니면(세션이 없거나 Kratos가 쓸 수 없다고 답한 경우 포함)이나 회원이 아닌(urlclient.Member) subject의 세션이면 access_denied로
// 거부한다. 2단계 인증을 거치지 않은(urlclient.SecondFactorDone) 회원 subject의 세션이면 거부하지 않고 인가 화면으로 보내고, 인가
// 화면이 그 세션으로 읽고 수락하는 요청에는 apierror.SecondFactorRequired로 답한다. UIURL이 없으면 거부한다.
func (s *Service) Start(ctx context.Context, session Session, challenge string) (string, error) {
	req, err := s.Requests.ConsentRequest(ctx, challenge)
	if err != nil {
		return "", err
	}
	_, registered, err := audience(req)
	if err != nil {
		return "", err
	}
	done, pending := true, false
	if urlclient.Is(req) && registered {
		found, err := s.subjectSession(ctx, session, value(req.Subject))
		if err != nil {
			return "", err
		}
		member := urlclient.Member(found)
		done = member && urlclient.SecondFactorDone(found)
		pending = !done && member
	}
	switch {
	case !registered:
		return s.reject(ctx, challenge, invalidTarget)
	case !done && (!pending || s.UIURL == ""):
		return s.reject(ctx, challenge, rejection)
	case !urlclient.Is(req) && (value(req.Skip) || value(value(req.Client).SkipConsent)):
		return s.accept(ctx, session, req, urlclient.GrantScope(req, s.ClientIDs, urlclient.Choice{}))
	case s.UIURL != "":
		return withChallenge(s.UIURL, "consent_challenge", challenge)
	default:
		return s.reject(ctx, challenge, rejection)
	}
}

// Decide는 session의 사용자가 challenge의 인가 요청을 accept이면 choice로 정한 urlclient.GrantScope의 scope로 수락하고(accept) 아니면 거부한
// redirect_to다. client_id가 https 주소인 클라이언트는 회원이 아닌(urlclient.Member) 세션이면 거부하고, 2단계 인증을 거친 세션이
// 아니면(urlclient.SecondFactorDone) accept일 때 수락도 거부도 하지 않고 apierror.SecondFactorRequired이고, 줄 scope에
// 읽기, 쓰기, 선택 scope가 없으면(urlclient.GrantsResource) accept여도 거부한다. session이 인가 요청의 subject가 아니면
// apierror.ConsentForbidden이다(authorized).
func (s *Service) Decide(ctx context.Context, session Session, challenge string, accept bool,
	choice Choice) (string, error) {
	req, found, err := s.authorized(ctx, session, challenge)
	if err != nil {
		return "", err
	}
	if !accept {
		return s.reject(ctx, challenge, rejection)
	}
	scope := urlclient.GrantScope(req, s.ClientIDs, choice)
	switch {
	case !urlclient.Is(req):
		return s.accept(ctx, session, req, scope)
	case !urlclient.Member(found):
		return s.reject(ctx, challenge, rejection)
	case !urlclient.SecondFactorDone(found):
		return "", apierror.SecondFactorRequired
	case !urlclient.GrantsResource(scope):
		return s.reject(ctx, challenge, rejection)
	}
	return s.accept(ctx, session, req, scope)
}

// Describe는 인가 화면이 보여 줄 challenge의 인가 요청 값이다. audience는 수락할 때 줄 값(audience)이고, scope는 표준
// 이름으로 바꾼 값(hydranames.StandardScopes)이다. 수락할 때는 클라이언트가 요청한 이름 그대로 준다. client_id가 https
// 주소인 클라이언트는 MetadataClient를 더하고, 이름을 보여 주지 않는 클라이언트의 ClientName은 비운다. session이 인가 요청의
// subject가 아니면 apierror.ConsentForbidden이다(authorized). client_id가 https 주소인 클라이언트는 session이 2단계 인증을
// 거친 세션이 아니면(urlclient.SecondFactorDone) apierror.SecondFactorRequired다. 회원이 아닌(urlclient.Member) 세션이면 인가 요청을
// access_denied로 거부하고 410 apierror.InvalidConsentChallenge다.
func (s *Service) Describe(ctx context.Context, session Session, challenge string) (Description, error) {
	req, found, err := s.authorized(ctx, session, challenge)
	if err != nil {
		return Description{}, err
	}
	switch {
	case urlclient.Is(req) && !urlclient.Member(found):
		// 거부한 인가 요청을 다시 읽을 때 Hydra가 답하는 것과 같다
		_, err = s.reject(ctx, challenge, rejection)
		return Description{}, cmp.Or(err, error(apierror.InvalidConsentChallenge(http.StatusGone)))
	case urlclient.Is(req) && !urlclient.SecondFactorDone(found):
		return Description{}, apierror.SecondFactorRequired
	}
	granted, _, err := audience(req)
	if err != nil {
		return Description{}, err
	}
	out := Description{
		ClientID:          value(value(req.Client).ClientId),
		ClientName:        value(value(req.Client).ClientName),
		RequestedAudience: nonNil(granted),
		RequestedScope:    hydranames.StandardScopes(value(req.RequestedScope)),
	}
	if urlclient.Is(req) {
		if out.MetadataClient, err = urlclient.Describe(req, s.ClientIDs); err != nil {
			return Description{}, err
		}
		if !out.MetadataClient.Trusted {
			out.ClientName = ""
		}
	}
	return out, nil
}

// Refresh는 subject의 리프레시 토큰 갱신에 담을 현재 클레임(Claims)이다. subject identity가 없으면(Kratos 404)
// apierror.IdentityNotFound, state가 active가 아니면 apierror.IdentityInactive다.
func (s *Service) Refresh(ctx context.Context, subject string) (map[string]any, error) {
	identity, found, err := s.Identities.Identity(ctx, subject)
	switch {
	case err != nil:
		return nil, err
	case !found:
		return nil, apierror.IdentityNotFound
	case value(identity.State) != kratosapi.Active:
		// Kratos는 active가 아닌 identity의 로그인을 거부하고 그 세션을 인정하지 않는다
		return nil, apierror.IdentityInactive
	}
	return identityclaims.Of(identity), nil
}

// accept는 req를 scope, audience(audience), subject identity의 클레임으로 수락하고 redirect_to를 반환한다. Hydra가
// 수락하면 session의 클라이언트 주소로 계정 접근 기록(accessrecord.Approved)을 쓴다. 클라이언트에 등록되지 않은 resource가 있으면
// invalid_target으로, subject identity가 없거나(Kratos 404) state가 active가 아니면 access_denied로 거부한다(reject).
func (s *Service) accept(
	ctx context.Context, session Session, req *hydraapi.OAuth2ConsentRequest, scope []string,
) (string, error) {
	granted, registered, err := audience(req)
	switch {
	case err != nil:
		return "", err
	case !registered:
		return s.reject(ctx, req.Challenge, invalidTarget)
	}
	identity, found, err := s.Identities.Identity(ctx, value(req.Subject))
	switch {
	case err == nil && (!found || value(identity.State) != kratosapi.Active):
		// 리프레시 토큰 갱신(Refresh)과 같은 조건으로, 토큰을 갱신할 수 없는 identity에는 처음부터 발급하지 않는다
		return s.reject(ctx, req.Challenge, rejection)
	case err != nil:
		return "", err
	}
	claims := urlclient.TokenClaims(req, identityclaims.Of(identity))
	to, err := redirect(s.Requests.AcceptConsentRequest(ctx, req.Challenge, map[string]any{
		"grant_scope":                 scope,
		"grant_access_token_audience": granted,
		"session":                     map[string]any{"access_token": claims, "id_token": claims},
	}))
	if err != nil {
		return "", err
	}
	accessrecord.Approved(s.Records, value(req.Subject), session.Address, value(value(req.Client).ClientId), scope)
	return to, nil
}

// reject는 challenge의 인가 요청을 OAuth 2.0 오류 body(rejection, invalidTarget)로 거부하고 redirect_to를 반환한다.
func (s *Service) reject(ctx context.Context, challenge string, body map[string]any) (string, error) {
	return redirect(s.Requests.RejectConsentRequest(ctx, challenge, body))
}

// redirect는 인가 요청이나 로그아웃 요청을 수락하거나 거부한 Hydra 응답의 redirect_to다. redirect_to가 없으면 err다.
func redirect(redirectTo string, err error) (string, error) {
	if err != nil {
		return "", err
	}
	if redirectTo == "" {
		return "", errors.New("redirect_to가 없음")
	}
	return redirectTo, nil
}

func nonNil(list []string) []string {
	if list == nil {
		return []string{}
	}
	return list
}
