package clientid_test

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/onprem-hipster-timer/auth/internal/clientid"
)

const badGateway = "HTTP/1.1 502 Bad gateway\r\nContent-Length: 0\r\n\r\n"

func TestFetchProxyAddresses(t *testing.T) {
	t.Run("IPv6 주소는 대괄호로 감싼 CONNECT 대상이다", func(t *testing.T) {
		s := serve(t, nil)
		p := startProxy(t, func(string) string { return badGateway })
		opts := options(t, s, map[string][]string{docHost: {"::1"}})
		opts.Proxy = p.Addr().String()
		_, err := clientid.New(opts).Fetch(t.Context(), docURL)
		requireFailure(t, err, clientid.ReasonUnreachable, true)
		_, targets := p.seen()
		assert.Equal(t, []string{fmt.Sprintf("[::1]:%d", opts.Port)}, targets)
	})
	t.Run("이름이 여러 주소로 풀려도 터널은 앞의 네 주소까지만 시도한다", func(t *testing.T) {
		s := serve(t, nil)
		p := startProxy(t, func(string) string { return badGateway })
		var addrs []string
		for i := 2; i < 42; i++ {
			addrs = append(addrs, fmt.Sprintf("127.0.0.%d", i))
		}
		opts := options(t, s, map[string][]string{docHost: addrs})
		opts.Proxy = p.Addr().String()
		_, err := clientid.New(opts).Fetch(t.Context(), docURL)
		requireFailure(t, err, clientid.ReasonUnreachable, true)
		conns, _ := p.seen()
		assert.Equal(t, 4, conns)
	})
	t.Run("프록시가 한 주소에는 407로, 다른 주소에는 502로 답하면 다시 시도할 수 있는 연결 오류다", func(t *testing.T) {
		s := serve(t, nil)
		first := true
		p := startProxy(t, func(string) string {
			if first {
				first = false
				return "HTTP/1.1 407 Request rejected by proxy\r\nContent-Length: 0\r\n\r\n"
			}
			return badGateway
		})
		opts := options(t, s, map[string][]string{docHost: {"127.0.0.2", "127.0.0.3"}})
		opts.Proxy = p.Addr().String()
		_, err := clientid.New(opts).Fetch(t.Context(), docURL)
		requireFailure(t, err, clientid.ReasonUnreachable, true)
		conns, _ := p.seen()
		assert.Equal(t, 2, conns)
	})
}
