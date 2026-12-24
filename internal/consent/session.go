package consent

import (
	"context"

	"github.com/onprem-hipster-timer/auth/internal/apierror"
	"github.com/onprem-hipster-timer/auth/internal/ory/hydraapi"
	"github.com/onprem-hipster-timer/auth/internal/ory/kratosapi"
)

// subjectSession은 session으로 찾은 Kratos 세션이 subject의 세션이면 그 세션이고, 아니면(세션이 없는 경우 포함) nil이다.
func (s *Service) subjectSession(ctx context.Context, session Session, subject string) (*kratosapi.Session, error) {
	if session.Token == "" && session.Cookie == "" {
		return nil, nil
	}
	found, err := s.Sessions.Session(ctx, session.Token, session.Cookie)
	if err != nil || found == nil || found.Identity == nil || found.Identity.Id == "" || found.Identity.Id != subject {
		return nil, err
	}
	return found, nil
}

// requireSubject는 session으로 찾은 subject의 Kratos 세션이다(subjectSession). 없으면 apierror.ConsentForbidden이다.
func (s *Service) requireSubject(ctx context.Context, session Session, subject *string) (*kratosapi.Session, error) {
	found, err := s.subjectSession(ctx, session, value(subject))
	if err == nil && found == nil {
		return nil, apierror.ConsentForbidden
	}
	return found, err
}

// authorized는 challenge의 인가 요청과 session으로 찾은 그 subject의 Kratos 세션이다. 세션의 identity가 인가 요청의 subject가
// 아니면(세션이 없는 경우 포함) apierror.ConsentForbidden이다.
func (s *Service) authorized(
	ctx context.Context, session Session, challenge string,
) (*hydraapi.OAuth2ConsentRequest, *kratosapi.Session, error) {
	if session.Token == "" && session.Cookie == "" {
		return nil, nil, apierror.ConsentForbidden
	}
	req, err := s.Requests.ConsentRequest(ctx, challenge)
	if err != nil {
		return nil, nil, err
	}
	found, err := s.requireSubject(ctx, session, req.Subject)
	return req, found, err
}
