package consent

import (
	"context"
	"encoding/json/v2"
	"errors"
	"net/url"
)

// Requests는 Hydra 관리 API의 승인 요청을 읽고 수락하거나 거부한다(internal/hydra). ConsentRequest는 승인 요청 JSON
// 본문이고, 수락과 거부는 body를 JSON으로 보내고 Hydra가 반환한 redirect_to(없으면 빈 값)를 반환한다.
type Requests interface {
	ConsentRequest(ctx context.Context, challenge string) ([]byte, error)
	AcceptConsentRequest(ctx context.Context, challenge string, body any) (string, error)
	RejectConsentRequest(ctx context.Context, challenge string, body any) (string, error)
}

// IdentityReader는 Kratos 관리 API에서 identity JSON 본문을 읽는다(internal/kratosadmin). Kratos에 없으면(404) found가
// false이고 err는 nil이다.
type IdentityReader interface {
	Identity(ctx context.Context, id string) (body []byte, found bool, err error)
}

// SessionFinder는 X-Session-Token token과 Cookie 헤더 cookie로 찾은 세션의 identity id를 반환한다(internal/whoami). 세션이
// 없으면 빈 값이다.
type SessionFinder interface {
	IdentityID(ctx context.Context, token, cookie string) (string, error)
}

// Service는 승인 요청과 리프레시 토큰 갱신을 판정한다.
type Service struct {
	// UIURL은 사용자 승인이 필요한 승인 요청에서 브라우저를 보낼 화면 주소다. 비어 있으면 그런 승인 요청은 거부한다
	UIURL      string
	Requests   Requests
	Identities IdentityReader
	Sessions   SessionFinder
}

var (
	// ErrForbidden은 세션이 없거나 세션의 identity가 승인 요청의 subject가 아니라는 뜻이다.
	ErrForbidden = errors.New("승인 요청의 subject와 다른 세션")
	// ErrIdentityNotFound는 리프레시 토큰의 subject identity가 Kratos에 없다는(404) 뜻이다.
	ErrIdentityNotFound = errors.New("토큰의 subject인 identity가 없음")
	// ErrIdentityInactive는 리프레시 토큰의 subject identity의 state가 active가 아니라는 뜻이다.
	ErrIdentityInactive = errors.New("토큰의 subject인 identity가 비활성 상태")
	// errUpstream은 Hydra, Kratos 응답을 승인 요청의 문제로 볼 수 없다는 뜻이다. Hydra의 4xx 응답도 이와 함께 있으면 502다.
	errUpstream = errors.New("승인 요청을 처리할 Hydra, Kratos 응답을 사용할 수 없음")
)

// rejection은 사용자 승인이 필요한 승인 요청을 거부할 때 Hydra에 보내는 OAuth 2.0 오류다(RFC 6749 4.1.2.1).
var rejection = map[string]any{
	"error":             "access_denied",
	"error_description": "The resource owner or authorization server denied the request.",
}

// consentRequest는 Hydra 관리 API의 승인 요청 중 Service가 읽는 값이다.
type consentRequest struct {
	Challenge         string   `json:"challenge"`
	Subject           string   `json:"subject"`
	Skip              bool     `json:"skip"`
	RequestedScope    []string `json:"requested_scope"`
	RequestedAudience []string `json:"requested_access_token_audience"`
	Client            struct {
		ClientID    string `json:"client_id"`
		ClientName  string `json:"client_name"`
		SkipConsent bool   `json:"skip_consent"`
	} `json:"client"`
}

// Start는 challenge의 승인 요청을 처음 받았을 때 브라우저를 보낼 주소다. Hydra가 skip으로 답하거나 클라이언트의 skip_consent가
// true이면 수락하고(accept), 그 밖에는 UIURL이 있으면 consent_challenge를 붙인 UIURL, 없으면 거부한(reject) redirect_to다.
func (s *Service) Start(ctx context.Context, challenge string) (string, error) {
	req, err := s.consentRequest(ctx, challenge)
	if err != nil {
		return "", err
	}
	switch {
	case req.Skip || req.Client.SkipConsent:
		return s.accept(ctx, req)
	case s.UIURL != "":
		return withChallenge(s.UIURL, challenge)
	default:
		return s.reject(ctx, challenge)
	}
}

// Decide는 session의 사용자가 challenge의 승인 요청을 accept이면 수락하고(accept) 아니면 거부한 redirect_to다. session이
// 승인 요청의 subject가 아니면 ErrForbidden이다(authorized).
func (s *Service) Decide(ctx context.Context, session Session, challenge string, accept bool) (string, error) {
	req, err := s.authorized(ctx, session, challenge)
	if err != nil {
		return "", err
	}
	if accept {
		return s.accept(ctx, req)
	}
	return s.reject(ctx, challenge)
}

// Describe는 승인 화면이 보여 줄 challenge의 승인 요청 값이다. session이 승인 요청의 subject가 아니면 ErrForbidden이다(authorized).
func (s *Service) Describe(ctx context.Context, session Session, challenge string) (Description, error) {
	req, err := s.authorized(ctx, session, challenge)
	if err != nil {
		return Description{}, err
	}
	return Description{
		ClientID:          req.Client.ClientID,
		ClientName:        req.Client.ClientName,
		RequestedAudience: nonNil(req.RequestedAudience),
		RequestedScope:    nonNil(req.RequestedScope),
	}, nil
}

// Refresh는 subject의 리프레시 토큰 갱신에 담을 현재 클레임(Claims)이다. subject identity가 없으면(Kratos 404)
// ErrIdentityNotFound, state가 active가 아니면 ErrIdentityInactive다.
func (s *Service) Refresh(ctx context.Context, subject string) (map[string]any, error) {
	identity, found, err := s.identity(ctx, subject)
	switch {
	case err != nil:
		return nil, err
	case !found:
		return nil, ErrIdentityNotFound
	case identity.State != "active":
		// Kratos는 active가 아닌 identity의 로그인을 거부하고 그 세션을 인정하지 않는다
		return nil, ErrIdentityInactive
	}
	return Claims(identity), nil
}

// authorized는 challenge의 승인 요청이다. session으로 찾은 세션의 identity가 승인 요청의 subject가
// 아니면(세션이 없는 경우 포함) ErrForbidden이다.
func (s *Service) authorized(ctx context.Context, session Session, challenge string) (consentRequest, error) {
	if session.Token == "" && session.Cookie == "" {
		return consentRequest{}, ErrForbidden
	}
	identityID, err := s.Sessions.IdentityID(ctx, session.Token, session.Cookie)
	if err != nil {
		return consentRequest{}, err
	}
	req, err := s.consentRequest(ctx, challenge)
	if err != nil {
		return consentRequest{}, err
	}
	if identityID == "" || identityID != req.Subject {
		return consentRequest{}, ErrForbidden
	}
	return req, nil
}

func (s *Service) consentRequest(ctx context.Context, challenge string) (consentRequest, error) {
	var req consentRequest
	data, err := s.Requests.ConsentRequest(ctx, challenge)
	if err != nil {
		return req, err
	}
	err = json.Unmarshal(data, &req)
	return req, err
}

// accept는 req를 요청한 scope와 audience, subject identity의 클레임으로 수락하고 redirect_to를 반환한다. subject identity가
// 없거나(Kratos 404) state가 active가 아니면 수락하지 않고 reject로 거부한다.
func (s *Service) accept(ctx context.Context, req consentRequest) (string, error) {
	identity, found, err := s.identity(ctx, req.Subject)
	switch {
	case err == nil && (!found || identity.State != "active"):
		// 리프레시 토큰 갱신(Refresh)과 같은 조건으로, 토큰을 갱신할 수 없는 identity에는 처음부터 발급하지 않는다
		return s.reject(ctx, req.Challenge)
	case err != nil:
		// identity를 읽지 못한 것은 승인 요청의 문제가 아니다
		return "", errors.Join(errUpstream, err)
	}
	claims := Claims(identity)
	return redirect(s.Requests.AcceptConsentRequest(ctx, req.Challenge, map[string]any{
		"grant_scope":                 nonNil(req.RequestedScope),
		"grant_access_token_audience": nonNil(req.RequestedAudience),
		"session":                     map[string]any{"access_token": claims, "id_token": claims},
	}))
}

// identity는 Kratos 관리 API에서 읽은 id의 identity다. Kratos에 없으면(404) found가 false다.
func (s *Service) identity(ctx context.Context, id string) (identity Identity, found bool, err error) {
	data, found, err := s.Identities.Identity(ctx, id)
	if err != nil || !found {
		return identity, found, err
	}
	err = json.Unmarshal(data, &identity)
	return identity, found, err
}

// reject는 challenge의 승인 요청을 access_denied로 거부하고 redirect_to를 반환한다.
func (s *Service) reject(ctx context.Context, challenge string) (string, error) {
	return redirect(s.Requests.RejectConsentRequest(ctx, challenge, rejection))
}

// redirect는 승인 요청을 수락하거나 거부한 Hydra 응답의 redirect_to다. redirect_to가 없으면 errUpstream이다.
func redirect(redirectTo string, err error) (string, error) {
	if err != nil {
		return "", err
	}
	if redirectTo == "" {
		return "", errors.Join(errUpstream, errors.New("redirect_to가 없음"))
	}
	return redirectTo, nil
}

// withChallenge는 address의 쿼리 문자열에 consent_challenge를 더한 주소다.
func withChallenge(address, challenge string) (string, error) {
	u, err := url.Parse(address)
	if err != nil {
		return "", err
	}
	query := u.Query()
	query.Set("consent_challenge", challenge)
	u.RawQuery = query.Encode()
	return u.String(), nil
}

func nonNil(list []string) []string {
	if list == nil {
		return []string{}
	}
	return list
}
