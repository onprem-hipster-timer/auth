package hooktoken

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"time"

	"github.com/onprem-hipster-timer/auth/internal/adapter/outbound"
	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// errInvalidClient는 Hydra가 토큰 요청에 invalid_client로 답했다는 뜻이다. 훅 클라이언트가 Hydra에 없거나 비밀 값이 다르다.
var errInvalidClient = errors.New("토큰 요청에 Hydra가 invalid_client로 응답함")

// register는 같은 id의 클라이언트를 Hydra 관리 API에서 지우고 훅 클라이언트 파일의 클라이언트를 만든다.
func (t *Tokens) register(ctx context.Context) error {
	status, _, err := t.call(ctx, http.MethodDelete, t.adminURL+"/admin/clients/"+url.PathEscape(t.client.ID), "", nil)
	if err != nil {
		return err
	}
	if status != http.StatusNoContent && status != http.StatusNotFound {
		return fmt.Errorf("훅 클라이언트 삭제에 Hydra 관리 API가 %d로 응답함", status)
	}
	status, _, err = t.call(ctx, http.MethodPost, t.adminURL+"/admin/clients", "application/json", t.body)
	if err != nil {
		return err
	}
	if status != http.StatusCreated {
		return fmt.Errorf("훅 클라이언트 생성에 Hydra 관리 API가 %d로 응답함", status)
	}
	log.Printf("훅 클라이언트 %s를 Hydra에 등록함", t.client.ID)
	return nil
}

// request는 client credentials grant(client_secret_post)로 훅 클라이언트의 audience 토큰을 받고, 그 토큰과 유효 시간(expires_in)을
// 반환한다.
func (t *Tokens) request(ctx context.Context) (string, time.Duration, error) {
	form := url.Values{
		"grant_type": {"client_credentials"}, "client_id": {t.client.ID}, "client_secret": {t.client.Secret},
		"audience": {t.client.Audience[0]},
	}
	formType := "application/x-www-form-urlencoded"
	status, body, err := t.call(ctx, http.MethodPost, t.publicURL+layout.HydraTokenPath, formType, []byte(form.Encode()))
	if err != nil {
		return "", 0, err
	}
	if status != http.StatusOK {
		var e oauthError
		if json.Unmarshal(body, &e) == nil && e.Code == "invalid_client" {
			return "", 0, errInvalidClient
		}
		return "", 0, fmt.Errorf("토큰 요청에 Hydra가 %d로 응답함", status)
	}
	var r tokenResponse
	if err := json.Unmarshal(body, &r); err != nil || r.AccessToken == "" {
		return "", 0, errors.New("토큰 요청에 Hydra가 access_token 없이 응답함")
	}
	return r.AccessToken, time.Duration(r.ExpiresIn) * time.Second, nil
}

// call은 address에 body를 method로 보내고 응답 상태와 본문을 반환한다. contentType이 비어 있으면 Content-Type을 넣지 않는다.
func (t *Tokens) call(ctx context.Context, method, address, contentType string, body []byte) (int, []byte, error) {
	req, err := http.NewRequestWithContext(ctx, method, address, bytes.NewReader(body))
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Accept", "application/json")
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	return outbound.Fetch(t.http, req)
}
