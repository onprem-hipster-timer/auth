// Package kratosadmin은 Kratos 관리 API로 identity를 읽는다. 읽은 identity로 무엇을 할지는 정하지 않는다(internal/consent).
package kratosadmin

import (
	"context"
	"encoding/json/v2"
	"errors"
	"net/http"
	"net/url"
	"strconv"

	"github.com/onprem-hipster-timer/auth/internal/adapter/outbound"
	"github.com/onprem-hipster-timer/auth/internal/ory/kratosapi"
)

// Client는 Kratos 관리 API를 호출한다.
type Client struct {
	adminURL string
	client   *http.Client
}

// New는 adminURL(예: http://127.0.0.1:4434)의 관리 API를 client로 호출하는 Client다.
func New(adminURL string, client *http.Client) *Client {
	return &Client{adminURL: adminURL, client: client}
}

// statusError는 Kratos 관리 API가 답한 2xx가 아닌 상태다.
type statusError int

func (e statusError) Error() string { return "Kratos 응답 " + strconv.Itoa(int(e)) }

// Identity는 id의 identity다. 모르는 필드는 무시한다. Kratos가 404로 답하면 found가 false이고 err는 nil이다. 그 밖의 2xx가
// 아닌 상태로 답하거나, 본문을 identity로 읽을 수 없거나(traits가 객체나 null이 아닌 경우 포함), Kratos에 닿지 않으면 err다.
func (c *Client) Identity(ctx context.Context, id string) (identity *kratosapi.Identity, found bool, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.adminURL+"/admin/identities/"+url.PathEscape(id), nil)
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("Accept", "application/json")
	status, data, err := outbound.Fetch(c.client, req)
	switch {
	case err != nil:
		return nil, false, err
	case status == http.StatusNotFound:
		return nil, false, nil
	case status/100 != 2:
		return nil, false, statusError(status)
	}
	identity = new(kratosapi.Identity)
	if err := json.Unmarshal(data, identity); err != nil {
		return nil, false, err
	}
	if _, isObject := identity.Traits.(map[string]any); identity.Traits != nil && !isObject {
		return nil, false, errors.New("identity의 traits가 객체가 아님")
	}
	return identity, true, nil
}
