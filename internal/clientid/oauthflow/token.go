package oauthflow

import (
	"context"
	"encoding/base64"
	"encoding/json/v2"
	"log"
	"net/url"
	"strings"
	"time"
)

// tokenSyncTimeout은 토큰 요청 하나가 문서를 다시 읽고 Hydra 클라이언트를 맞추기를 기다리는 시간이다.
const tokenSyncTimeout = 10 * time.Second

// TokenBody는 토큰 요청 본문 body(application/x-www-form-urlencoded)를 Hydra로 넘길 본문이다. 넘기기 전에 요청한 클라이언트의 Hydra
// 클라이언트를 지금 문서에 맞춘다(refresh).
//
// client_id와 redirect_uri가 하나씩이고, client_id가 https://로 시작하며, redirect_uri가 localhost나 [::1] 표기의 루프백 http
// 주소이면 redirect_uri를 Hydra로 보내는 표기로 바꾸고, 그 밖에는 body 그대로다. Hydra가 redirect_uri를 인가 요청의 것과 비교한다.
func (s *Service) TokenBody(ctx context.Context, body []byte) []byte {
	form, err := url.ParseQuery(string(body))
	if err != nil {
		return body
	}
	s.refresh(ctx, tokenClientID(form))
	if len(form["client_id"]) != 1 || !isURL(form.Get("client_id")) || len(form["redirect_uri"]) != 1 {
		return body
	}
	hydraURI, host := toHydra(form.Get("redirect_uri"))
	if host == "" {
		return body
	}
	form.Set("redirect_uri", hydraURI)
	return []byte(form.Encode())
}

// refresh는 기억한 문서가 없는 https 주소의 id가 이 패키지가 Hydra에 만든 클라이언트이면 문서를 다시 읽어 맞춘다(client). 인가 요청 없이
// 리프레시 토큰만 쓰는 클라이언트의 jwks_uri, 서명 알고리즘도 이때 바뀐다. 맞추지 못하면 까닭을 기록하고 Hydra 클라이언트를 그대로 둔다.
func (s *Service) refresh(ctx context.Context, id string) {
	if !isURL(id) {
		return
	}
	if _, ok := s.clients.Get(id); ok {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, tokenSyncTimeout)
	defer cancel()
	// Hydra에 없는 클라이언트는 토큰을 받을 수 없으므로 문서를 가져오지 않는다
	if got, err := s.hydra.Get(ctx, id); err != nil || value(got.Owner) != Owner {
		return
	}
	if _, err := s.client(ctx, id); err != nil {
		log.Printf("토큰 요청에서 문서로 맞추지 못한 클라이언트: %v", err)
	}
}

// tokenClientID는 토큰 요청 form의 client_id다. 없으면 client_assertion(JWT)의 sub다. 서명은 Hydra가 확인하므로 여기서는 맞출
// 클라이언트를 찾는 데만 쓴다.
func tokenClientID(form url.Values) string {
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
