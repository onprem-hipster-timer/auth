package oauthflow

import (
	"context"
	"encoding/base64"
	"encoding/json/v2"
	"net/url"
	"strings"

	"github.com/onprem-hipster-timer/auth/internal/clientid/tempclaudecoderedirect"
)

// Token은 토큰 요청 본문 body(application/x-www-form-urlencoded)를 Hydra로 넘길 본문이다. 요청한 클라이언트(tokenClientID)가
// https://로 시작하면 넘기기 전에 그 Hydra 클라이언트를 지금 문서에 맞추고(refresh), 등록된 redirect URI로 본문의 localhost
// redirect_uri를 인가 요청과 같은 표기로 바꾼다(tempclaudecoderedirect.TokenBody). 그 밖에는 body 그대로다.
func (s *Service) Token(ctx context.Context, body []byte) []byte {
	form, err := url.ParseQuery(string(body))
	if err != nil {
		return body
	}
	id := tokenClientID(form)
	if !isURL(id) {
		return body
	}
	s.refresh(ctx, id)
	return tempclaudecoderedirect.TokenBody(body, func() []string {
		if c, ok := s.clients.Get(id); ok {
			return c.RedirectURIs
		}
		uris, _ := s.failed.Get(id)
		return uris
	})
}

// tokenClientID는 토큰 요청 form의 client_id다. 없으면 client_assertion(JWT)의 sub이고, client_id가 여럿이면 빈 문자열이다. Hydra도
// 같은 순서로 클라이언트를 찾고 서명을 확인한다.
func tokenClientID(form url.Values) string {
	if len(form["client_id"]) > 1 {
		return ""
	}
	if id := form.Get("client_id"); id != "" {
		return id
	}
	_, rest, _ := strings.Cut(form.Get("client_assertion"), ".")
	payload, _, _ := strings.Cut(rest, ".")
	data, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil {
		return ""
	}
	var claims struct {
		Subject string `json:"sub"`
	}
	if json.Unmarshal(data, &claims) != nil {
		return ""
	}
	return claims.Subject
}
