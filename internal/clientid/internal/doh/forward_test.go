package doh_test

import (
	"context"
	"net"
	"net/http"
	"net/netip"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/net/dns/dnsmessage"
)

// forwarder는 s로 넘기는 UDP 주소를 띄우고, 그 주소에만 묻는 resolver와 주소를 돌려준다.
func forwarder(t *testing.T, s *dohServer) (*net.Resolver, string) {
	t.Helper()
	var lc net.ListenConfig
	conn, err := lc.ListenPacket(t.Context(), "udp", "127.0.0.1:0")
	require.NoError(t, err)
	stopped := make(chan error, 1)
	go func() { stopped <- client(s.Server).Forward(conn) }()
	t.Cleanup(func() {
		_ = conn.Close()
		assert.ErrorIs(t, <-stopped, net.ErrClosed)
	})
	address := conn.LocalAddr().String()
	return &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, _, _ string) (net.Conn, error) {
		var d net.Dialer
		return d.DialContext(ctx, "udp", address)
	}}, address
}

// exchange는 UDP 주소 address에 query를 보내고 받은 답이다.
func exchange(t *testing.T, address string, query []byte) []byte {
	t.Helper()
	var d net.Dialer
	conn, err := d.DialContext(t.Context(), "udp", address)
	require.NoError(t, err)
	defer func() { _ = conn.Close() }()
	require.NoError(t, conn.SetDeadline(time.Now().Add(5*time.Second)))
	_, err = conn.Write(query)
	require.NoError(t, err)
	answer := make([]byte, 4096)
	n, err := conn.Read(answer)
	require.NoError(t, err)
	return answer[:n]
}

func TestForward(t *testing.T) {
	t.Run("받은 질의를 글자 그대로 POST하고 답의 주소를 돌려준다", func(t *testing.T) {
		s := serveDNS(t, addresses("192.0.2.10", "2001:db8::10"))
		resolver, address := forwarder(t, s)
		addrs, err := resolver.LookupNetIP(t.Context(), "ip", host+".")
		require.NoError(t, err)
		assert.ElementsMatch(t, []netip.Addr{netip.MustParseAddr("192.0.2.10"), netip.MustParseAddr("2001:db8::10")}, addrs)

		query, err := (&dnsmessage.Message{Header: dnsmessage.Header{ID: 4321, RecursionDesired: true},
			Questions: []dnsmessage.Question{{Name: dnsmessage.MustNewName(host + "."), Type: dnsmessage.TypeA, Class: dnsmessage.ClassINET}},
		}).Pack()
		require.NoError(t, err)
		answer := exchange(t, address, query)
		_, bodies, _ := s.seen()
		assert.Equal(t, query, bodies[len(bodies)-1])
		var m dnsmessage.Message
		require.NoError(t, m.Unpack(answer))
		assert.EqualValues(t, 4321, m.ID)
		assert.Len(t, m.Answers, 1)
	})
	t.Run("NXDOMAIN 답은 이름이 없다는 답으로 돌려준다", func(t *testing.T) {
		resolver, _ := forwarder(t, serveDNS(t, func(_ dnsmessage.Question, m *dnsmessage.Message) { m.RCode = dnsmessage.RCodeNameError }))
		_, err := resolver.LookupNetIP(t.Context(), "ip", host+".")
		var failure *net.DNSError
		require.ErrorAs(t, err, &failure)
		assert.True(t, failure.IsNotFound)
	})
	t.Run("DNS over HTTPS 서버가 503으로 답하면 바로 SERVFAIL로 답하고 다음 질의도 받는다", func(t *testing.T) {
		resolver, _ := forwarder(t, serveHTTP(t, func(w http.ResponseWriter, _ dnsmessage.Header, _ dnsmessage.Question) {
			w.WriteHeader(http.StatusServiceUnavailable)
		}))
		for range 2 {
			start := time.Now()
			_, err := resolver.LookupNetIP(t.Context(), "ip", host+".")
			var failure *net.DNSError
			require.ErrorAs(t, err, &failure)
			assert.False(t, failure.IsNotFound)
			assert.Less(t, time.Since(start), time.Second)
		}
	})
}

func TestForwardContinues(t *testing.T) {
	t.Run("DNS 헤더보다 짧은 메시지에는 답하지 않고 다음 질의는 받는다", func(t *testing.T) {
		s := serveDNS(t, addresses("192.0.2.10"))
		resolver, address := forwarder(t, s)
		var d net.Dialer
		conn, err := d.DialContext(t.Context(), "udp", address)
		require.NoError(t, err)
		defer func() { _ = conn.Close() }()
		_, err = conn.Write([]byte{1, 2, 3})
		require.NoError(t, err)
		_, err = resolver.LookupNetIP(t.Context(), "ip", host+".")
		require.NoError(t, err)
		_, _, queries := s.seen()
		assert.Len(t, queries, 2, "A, AAAA 질의만 넘긴다")
	})
	t.Run("답이 늦는 질의가 있어도 다른 질의에는 먼저 답한다", func(t *testing.T) {
		release := make(chan struct{})
		slow := addresses("192.0.2.1")
		resolver, _ := forwarder(t, serveDNS(t, func(q dnsmessage.Question, m *dnsmessage.Message) {
			if q.Name.String() == "slow.example.com." {
				<-release
			}
			slow(q, m)
		}))
		done := make(chan error, 1)
		go func() {
			_, err := resolver.LookupNetIP(t.Context(), "ip", "slow.example.com.")
			done <- err
		}()
		_, err := resolver.LookupNetIP(t.Context(), "ip", host+".")
		require.NoError(t, err)
		close(release)
		require.NoError(t, <-done)
	})
}
