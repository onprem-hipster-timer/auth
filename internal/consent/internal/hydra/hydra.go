// Package hydra는 Hydra 관리 API로 인가 요청(Hydra의 consent request)과 로그아웃 요청(Hydra의 logout request)을 조회하고
// 수락하거나 거부한다. 어떤 요청을 수락하거나 거부할지는 정하지 않는다(internal/consent).
package hydra

import (
	"context"
	"encoding/json/v2"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/onprem-hipster-timer/auth/internal/adapter/outbound"
	"github.com/onprem-hipster-timer/auth/internal/apierror"
	"github.com/onprem-hipster-timer/auth/internal/ory/hydraapi"
)

// Client는 Hydra 관리 API를 호출한다.
type Client struct {
	adminURL string
	client   *http.Client
}

// New는 adminURL(예: http://127.0.0.1:4445)의 관리 API를 client로 호출하는 Client다.
func New(adminURL string, client *http.Client) *Client {
	return &Client{adminURL: adminURL, client: client}
}

// ConsentRequest는 challenge의 인가 요청이다. 모르는 필드는 무시한다. Hydra가 2xx로 답하지 않으면 call의 오류이고,
// 본문을 인가 요청으로 읽을 수 없으면 err다.
func (c *Client) ConsentRequest(ctx context.Context, challenge string) (*hydraapi.OAuth2ConsentRequest, error) {
	return get[hydraapi.OAuth2ConsentRequest](ctx, c, c.consentURL("", challenge), apierror.InvalidConsentChallenge)
}

// AcceptConsentRequest는 challenge의 인가 요청을 body(JSON)로 수락하고 응답의 redirect_to를 반환한다. 응답에 redirect_to가
// 없으면 빈 값이다. Hydra가 2xx로 답하지 않으면 call의 오류다.
func (c *Client) AcceptConsentRequest(ctx context.Context, challenge string, body any) (string, error) {
	return c.redirect(ctx, c.consentURL("/accept", challenge), body, apierror.InvalidConsentChallenge)
}

// RejectConsentRequest는 challenge의 인가 요청을 body(JSON)로 거부하고 응답의 redirect_to를 반환한다. 응답에 redirect_to가
// 없으면 빈 값이다. Hydra가 2xx로 답하지 않으면 call의 오류다.
func (c *Client) RejectConsentRequest(ctx context.Context, challenge string, body any) (string, error) {
	return c.redirect(ctx, c.consentURL("/reject", challenge), body, apierror.InvalidConsentChallenge)
}

// LogoutRequest는 challenge의 로그아웃 요청이다. 모르는 필드는 무시한다. Hydra가 2xx로 답하지 않으면 call의 오류이고,
// 본문을 로그아웃 요청으로 읽을 수 없으면 err다.
func (c *Client) LogoutRequest(ctx context.Context, challenge string) (*hydraapi.OAuth2LogoutRequest, error) {
	return get[hydraapi.OAuth2LogoutRequest](ctx, c, c.logoutURL("", challenge), apierror.InvalidLogoutChallenge)
}

// AcceptLogoutRequest는 challenge의 로그아웃 요청을 수락하고 응답의 redirect_to를 반환한다. 응답에 redirect_to가 없으면 빈
// 값이다. Hydra가 2xx로 답하지 않으면 call의 오류다.
func (c *Client) AcceptLogoutRequest(ctx context.Context, challenge string) (string, error) {
	return c.redirect(ctx, c.logoutURL("/accept", challenge), nil, apierror.InvalidLogoutChallenge)
}

// RejectLogoutRequest는 challenge의 로그아웃 요청을 거부한다. Hydra는 본문 없이 답한다. Hydra가 2xx로 답하지 않으면 call의 오류다.
func (c *Client) RejectLogoutRequest(ctx context.Context, challenge string) error {
	_, err := c.call(ctx, http.MethodPut, c.logoutURL("/reject", challenge), nil, apierror.InvalidLogoutChallenge)
	return err
}

// refusal은 Hydra가 5xx가 아닌 2xx 밖의 상태로 답한 요청의 오류다(apierror.InvalidConsentChallenge,
// apierror.InvalidLogoutChallenge).
type refusal = func(status int) apierror.Error

// get은 address에 GET한 응답 본문을 T로 읽는다. 모르는 필드는 무시한다.
func get[T any](ctx context.Context, c *Client, address string, refuse refusal) (*T, error) {
	data, err := c.call(ctx, http.MethodGet, address, nil, refuse)
	if err != nil {
		return nil, err
	}
	var out T
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// redirect는 address에 body를 PUT하고 응답의 redirect_to를 반환한다.
func (c *Client) redirect(ctx context.Context, address string, body any, refuse refusal) (string, error) {
	data, err := c.call(ctx, http.MethodPut, address, body, refuse)
	if err != nil {
		return "", err
	}
	var out hydraapi.OAuth2RedirectTo
	if err := json.Unmarshal(data, &out); err != nil {
		return "", err
	}
	return out.RedirectTo, nil
}

// consentURL은 인가 요청 주소 뒤에 action(빈 값, /accept, /reject)을 붙이고 challenge를 쿼리 문자열로 담은 주소다.
func (c *Client) consentURL(action, challenge string) string {
	return c.adminURL + "/admin/oauth2/auth/requests/consent" + action + "?" +
		url.Values{"consent_challenge": {challenge}}.Encode()
}

// logoutURL은 로그아웃 요청 주소 뒤에 action(빈 값, /accept, /reject)을 붙이고 challenge를 쿼리 문자열로 담은 주소다.
func (c *Client) logoutURL(action, challenge string) string {
	return c.adminURL + "/admin/oauth2/auth/requests/logout" + action + "?" +
		url.Values{"logout_challenge": {challenge}}.Encode()
}

// call은 address에 body(nil이 아니면 JSON)를 method로 보내고 2xx 응답 본문을 반환한다. 5xx가 아닌 그 밖의 상태는 그 상태의
// refuse, 5xx는 err다.
func (c *Client) call(ctx context.Context, method, address string, body any, refuse refusal) ([]byte, error) {
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		reader = strings.NewReader(string(data))
	}
	req, err := http.NewRequestWithContext(ctx, method, address, reader)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	status, data, err := outbound.Fetch(c.client, req)
	if err != nil {
		return nil, err
	}
	switch {
	case status/100 == 2:
		return data, nil
	case status < http.StatusInternalServerError:
		return nil, refuse(status)
	}
	return nil, errors.New("Hydra 응답 " + strconv.Itoa(status))
}
