package oauthflow

import (
	"context"
	"encoding/base64"
	"encoding/json/v2"
	"net/url"
	"strings"
)

// TokenBody는 토큰 요청 본문 body(application/x-www-form-urlencoded)를 Hydra로 넘길 본문이다. 넘기기 전에 요청한 클라이언트의 Hydra
// 클라이언트를 지금 문서에 맞춘다(refresh).
//
// 요청한 클라이언트(tokenClientID)가 https://로 시작하고, redirect_uri가 하나이며, 그 값이 localhost나 [::1] 표기의 루프백 http
// 주소이면 redirect_uri를 Hydra로 보내는 표기로 바꾸고, 그 밖에는 body 그대로다. Hydra가 redirect_uri를 인가 요청의 것과 비교한다.
func (s *Service) TokenBody(ctx context.Context, body []byte) []byte {
	form, err := url.ParseQuery(string(body))
	if err != nil {
		return body
	}
	id := tokenClientID(form)
	if !isURL(id) {
		return body
	}
	s.refresh(ctx, id)
	if len(form["redirect_uri"]) != 1 {
		return body
	}
	hydraURI, host := toHydra(form.Get("redirect_uri"))
	if host == "" {
		return body
	}
	form.Set("redirect_uri", hydraURI)
	return []byte(form.Encode())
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
