// Package tokenrequest는 토큰 요청에서 Hydra가 인증할 클라이언트의 id를 읽는다.
package tokenrequest

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json/v2"
	"errors"
	"net/http"
	"net/url"
	"strings"
)

// maxFormMemory는 멀티파트 본문을 메모리에 두는 상한이다. Hydra가 토큰 요청 본문을 읽는 상한과 같다.
const maxFormMemory = 1 << 20

// ClientID는 Content-Type이 contentType, Authorization이 authorization, 본문이 body인 토큰 요청의 클라이언트 id다. Hydra와 같은
// 순서로 읽는다. client_assertion_type이 없으면 Basic 인증의 id가 먼저이고, 다음은 본문의 첫 client_id, 그다음은
// client_assertion(JWT)의 sub다. 서명은 Hydra가 확인한다. 찾지 못하면 빈 문자열이다.
func ClientID(ctx context.Context, contentType, authorization string, body []byte) string {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "/", bytes.NewReader(body))
	if err != nil {
		return ""
	}
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("Authorization", authorization)
	// 폼 본문에 읽을 수 없는 항목이 있으면 Hydra와 같이 그 항목만 버리고 읽는다
	if err := req.ParseMultipartForm(maxFormMemory); err != nil && !errors.Is(err, http.ErrNotMultipart) {
		return ""
	}
	if req.MultipartForm != nil {
		defer func() { _ = req.MultipartForm.RemoveAll() }()
	}
	if id, _, ok := req.BasicAuth(); ok && req.PostForm.Get("client_assertion_type") == "" {
		id, _ = url.QueryUnescape(id)
		return id
	}
	if id := req.PostForm.Get("client_id"); id != "" {
		return id
	}
	return subject(req.PostForm.Get("client_assertion"))
}

// subject는 JWT assertion의 sub다. 읽을 수 없으면 빈 문자열이다.
func subject(assertion string) string {
	_, rest, _ := strings.Cut(assertion, ".")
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
