// Package hydraclient는 Hydra 관리 API로 OAuth 2.0 클라이언트 하나를 읽고, 만들고, 바꾸고, 지운다.
package hydraclient

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"net/url"

	"github.com/onprem-hipster-timer/auth/internal/adapter/outbound"
	"github.com/onprem-hipster-timer/auth/internal/ory/hydraapi"
)

// ErrNotFound는 Hydra에 그 id의 클라이언트가 없다는 뜻이다(404).
var ErrNotFound = errors.New("클라이언트가 없음")

// ErrConflict는 같은 id의 클라이언트가 이미 있어 만들지 못했다는 뜻이다(409).
var ErrConflict = errors.New("같은 id의 클라이언트가 있음")

// StatusError는 Hydra가 2xx, 404, 409 밖의 상태로 답한 오류다.
type StatusError struct {
	Status int
}

func (e *StatusError) Error() string { return fmt.Sprintf("Hydra 관리 API 응답 %d", e.Status) }

// Client는 adminURL(예: http://127.0.0.1:4445)의 Hydra 관리 API를 client로 호출한다.
type Client struct {
	adminURL string
	client   *http.Client
}

// New는 adminURL의 관리 API를 client로 호출하는 Client다.
func New(adminURL string, client *http.Client) *Client {
	return &Client{adminURL: adminURL, client: client}
}

// Get은 id의 클라이언트다. 모르는 필드는 무시한다.
func (c *Client) Get(ctx context.Context, id string) (hydraapi.OAuth2Client, error) {
	var out hydraapi.OAuth2Client
	data, err := c.call(ctx, http.MethodGet, c.clientURL(id), nil)
	if err != nil {
		return out, err
	}
	return out, json.Unmarshal(data, &out)
}

// Create는 body의 클라이언트를 만든다. 같은 id가 있으면 ErrConflict다.
func (c *Client) Create(ctx context.Context, body hydraapi.OAuth2Client) error {
	_, err := c.call(ctx, http.MethodPost, c.adminURL+"/admin/clients", body)
	return err
}

// Update는 id의 클라이언트를 body로 바꾼다. body에 없는 필드는 Hydra의 기본값이 된다.
func (c *Client) Update(ctx context.Context, id string, body hydraapi.OAuth2Client) error {
	_, err := c.call(ctx, http.MethodPut, c.clientURL(id), body)
	return err
}

// UpdateMetadata는 id의 다른 설정을 그대로 두고 metadata만 바꾼다.
func (c *Client) UpdateMetadata(ctx context.Context, id string, metadata map[string]any) error {
	patch := []map[string]any{{"op": "add", "path": "/metadata", "value": metadata}}
	_, err := c.call(ctx, http.MethodPatch, c.clientURL(id), patch)
	return err
}

// Delete는 id의 클라이언트를 지운다. Hydra는 그 클라이언트에 발급한 인가 코드와 리프레시 토큰도 지운다.
func (c *Client) Delete(ctx context.Context, id string) error {
	_, err := c.call(ctx, http.MethodDelete, c.clientURL(id), nil)
	return err
}

// clientURL은 id를 경로 세그먼트 하나로 이스케이프한 클라이언트 주소다. id의 /도 이스케이프한다.
func (c *Client) clientURL(id string) string {
	return c.adminURL + "/admin/clients/" + url.PathEscape(id)
}

// call은 address에 body(nil이 아니면 JSON)를 method로 보내고 2xx 응답 본문을 반환한다.
func (c *Client) call(ctx context.Context, method, address string, body any) ([]byte, error) {
	var data []byte
	if body != nil {
		var err error
		if data, err = json.Marshal(body); err != nil {
			return nil, err
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, address, bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	status, out, err := outbound.Fetch(c.client, req)
	switch {
	case err != nil:
		return nil, err
	case status/100 == 2:
		return out, nil
	case status == http.StatusNotFound:
		return nil, ErrNotFound
	case status == http.StatusConflict:
		return nil, ErrConflict
	}
	return nil, &StatusError{Status: status}
}
