package consent

import (
	"cmp"
	"context"
	"net/http"

	"github.com/onprem-hipster-timer/auth/internal/apierror"
	"github.com/onprem-hipster-timer/auth/internal/consent/internal/urlclient"
	"github.com/onprem-hipster-timer/auth/internal/ory/hydraapi"
)

// Logout은 challenge의 로그아웃 요청을 처음 받았을 때 브라우저를 보낼 주소다. 클라이언트가 id_token_hint로 시작한
// 요청(rp_initiated)은 수락하고(accept) Hydra가 반환한 redirect_to를 반환한다. 그 밖의 요청은 OpenID Connect RP-Initiated
// Logout 1.0 2절에 따라 사용자의 확인이 필요하므로, 거부하고(reject) apierror.IDTokenHintRequired를 반환한다.
// client_id가 https 주소인 클라이언트(urlclient.Owns)가 id_token_hint로 시작한 요청은 logout_challenge를 붙인 UIURL이고, UIURL이
// 없으면 거부하고 apierror.LogoutNotAllowed를 반환한다.
func (s *Service) Logout(ctx context.Context, _ Session, challenge string) (string, error) {
	req, err := s.Logouts.LogoutRequest(ctx, challenge)
	if err != nil {
		return "", err
	}
	refusal := apierror.LogoutNotAllowed
	switch {
	case s.asksLogout(req):
		return withChallenge(s.UIURL, "logout_challenge", challenge)
	case !value(req.RpInitiated):
		refusal = apierror.IDTokenHintRequired
	case !urlclient.Owns(req.Client):
		return redirect(s.Logouts.AcceptLogoutRequest(ctx, challenge))
	}
	return "", cmp.Or(s.Logouts.RejectLogoutRequest(ctx, challenge), error(refusal))
}

// asksLogout은 req를 인가 화면에서 사용자가 결정하는지다.
func (s *Service) asksLogout(req *hydraapi.OAuth2LogoutRequest) bool {
	return s.UIURL != "" && value(req.RpInitiated) && urlclient.Owns(req.Client)
}

// DescribeLogout은 인가 화면이 보여 줄 challenge의 로그아웃 요청 값이다(askedLogout).
func (s *Service) DescribeLogout(ctx context.Context, session Session, challenge string) (LogoutDescription, error) {
	req, err := s.askedLogout(ctx, session, challenge)
	if err != nil {
		return LogoutDescription{}, err
	}
	client, err := urlclient.DescribeLogout(req.Client, s.ClientIDs)
	if err != nil {
		return LogoutDescription{}, err
	}
	out := LogoutDescription{ClientID: value(req.Client.ClientId), MetadataClient: client}
	if client.Trusted {
		out.ClientName = client.DeclaredName
	}
	return out, nil
}

// DecideLogout은 challenge의 로그아웃 요청(askedLogout)을 accept이면 수락하고 redirect_to를 반환하며, 아니면 거부하고 빈 값을
// 반환한다.
func (s *Service) DecideLogout(ctx context.Context, session Session, challenge string, accept bool) (string, error) {
	if _, err := s.askedLogout(ctx, session, challenge); err != nil {
		return "", err
	}
	if !accept {
		return "", s.Logouts.RejectLogoutRequest(ctx, challenge)
	}
	return redirect(s.Logouts.AcceptLogoutRequest(ctx, challenge))
}

// askedLogout은 session의 사용자가 결정하는(asksLogout) challenge의 로그아웃 요청이다. session이 로그아웃 요청의 subject가 아니면
// (세션이 없는 경우 포함) apierror.ConsentForbidden이고, 인가 화면에서 결정하지 않는 요청이면 404 apierror.InvalidLogoutChallenge다.
func (s *Service) askedLogout(
	ctx context.Context, session Session, challenge string,
) (*hydraapi.OAuth2LogoutRequest, error) {
	if session.Token == "" && session.Cookie == "" {
		return nil, apierror.ConsentForbidden
	}
	req, err := s.Logouts.LogoutRequest(ctx, challenge)
	if err != nil {
		return nil, err
	}
	if _, err := s.requireSubject(ctx, session, req.Subject); err != nil {
		return nil, err
	}
	if !s.asksLogout(req) {
		return nil, apierror.InvalidLogoutChallenge(http.StatusNotFound)
	}
	return req, nil
}
