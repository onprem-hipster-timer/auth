package oauthflow

import (
	"context"
	"encoding/base64"
	"encoding/json/v2"
	"net/url"
	"strings"
)

// Token은 토큰 요청 본문 body(application/x-www-form-urlencoded)를 Hydra로 넘기기 전에, 요청한 클라이언트(tokenClientID)가
// https://로 시작하면 그 Hydra 클라이언트를 지금 문서에 맞춘다(refresh).
func (s *Service) Token(ctx context.Context, body []byte) {
	form, err := url.ParseQuery(string(body))
	if err != nil {
		return
	}
	if id := tokenClientID(form); isURL(id) {
		s.refresh(ctx, id)
	}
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
