package policy

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// MailSubmitHookTimeout 은 메일 제출 훅 요청 하나를 기다리는 시간의 상한이다.
const MailSubmitHookTimeout = 10 * time.Second

// MailSubmitHook 은 메일 제출이 성공했을 때 운영자가 정한 URL로 본문 {}인 POST를 한 번 보낸다(Courier).
// URL이 비어 있으면 보내지 않는다. 리다이렉트는 따라가지 않고, 2xx가 아닌 응답과 상한을 넘긴 요청은 실패다.
type MailSubmitHook struct {
	URL                     string
	headerName, headerValue string
	timeout                 time.Duration
	client                  *http.Client
}

// NewMailSubmitHook 은 url로 보내는 MailSubmitHook이다. header가 비어 있지 않으면 "이름: 값" 꼴이고 요청마다 그 헤더를 붙인다.
// 이름이 없거나 콜론이 없으면 오류다.
func NewMailSubmitHook(url, header string) (*MailSubmitHook, error) {
	h := &MailSubmitHook{
		URL:     url,
		timeout: MailSubmitHookTimeout,
		client: &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}},
	}
	if header != "" {
		name, value, ok := strings.Cut(header, ":")
		if name = strings.TrimSpace(name); !ok || name == "" {
			return nil, errors.New("헤더는 \"이름: 값\" 꼴이어야 함")
		}
		h.headerName, h.headerValue = name, strings.TrimSpace(value)
	}
	return h, nil
}

// Start 는 URL로 POST를 보내고 응답을 기다린다.
func (h *MailSubmitHook) Start(ctx context.Context) error {
	if h.URL == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, h.timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, h.URL, strings.NewReader("{}"))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if h.headerName != "" {
		req.Header.Set(h.headerName, h.headerValue)
	}
	resp, err := h.client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("POST %s: %s", h.URL, resp.Status)
	}
	return nil
}
