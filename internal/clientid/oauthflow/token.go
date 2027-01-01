package oauthflow

import (
	"context"

	"github.com/onprem-hipster-timer/auth/internal/clientid/oauthflow/internal/tokenrequest"
	"github.com/onprem-hipster-timer/auth/internal/clientid/tempclaudecoderedirect"
)

// Token은 Content-Type이 contentType, Authorization이 authorization인 토큰 요청 본문 body를 Hydra로 넘길 본문이다. 요청한
// 클라이언트(tokenrequest.ClientID)가 https://로 시작하면 넘기기 전에 그 Hydra 클라이언트를 지금 문서에 맞추고(refresh), 등록된
// redirect URI로 본문의 localhost redirect_uri를 인가 요청과 같은 표기로 바꾼다(tempclaudecoderedirect.TokenBody). 그 밖에는 body
// 그대로다. 문서를 확인할 수 없어 클라이언트를 지웠거나 Hydra 관리 API를 쓸 수 없으면 *Error다.
func (s *Service) Token(ctx context.Context, contentType, authorization string, body []byte) ([]byte, error) {
	id := tokenrequest.ClientID(ctx, contentType, authorization, body)
	if !isURL(id) {
		return body, nil
	}
	if err := s.refresh(ctx, id); err != nil {
		return nil, err
	}
	return tempclaudecoderedirect.TokenBody(body, func() []string {
		if c, ok := s.clients.Get(id); ok {
			return c.RedirectURIs
		}
		f, _ := s.failed.Get(id)
		return f.uris
	}), nil
}
