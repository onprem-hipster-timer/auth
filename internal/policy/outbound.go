package policy

import (
	"io"
	"net"
	"net/http"
	"time"
)

// newOutboundClient는 리다이렉트를 따라가지 않는 HTTP 클라이언트다. 연결은 connect, 응답 헤더는 response까지 기다리고,
// 요청 전체는 둘의 합까지 기다린다.
func newOutboundClient(connect, response time.Duration) *http.Client {
	return &http.Client{
		Transport: &http.Transport{
			DialContext:           (&net.Dialer{Timeout: connect}).DialContext,
			ResponseHeaderTimeout: response,
		},
		Timeout:       connect + response,
		CheckRedirect: noRedirect,
	}
}

// noRedirect는 리다이렉트 응답을 따라가지 않고 그대로 반환하게 한다(http.Client.CheckRedirect).
func noRedirect(*http.Request, []*http.Request) error {
	return http.ErrUseLastResponse
}

// fetch는 client로 req를 보내고 응답의 상태 코드와 본문을 반환한다.
func fetch(client *http.Client, req *http.Request) (status int, body []byte, err error) {
	resp, err := client.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	body, err = io.ReadAll(resp.Body)
	return resp.StatusCode, body, err
}
