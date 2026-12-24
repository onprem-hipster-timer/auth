// Package proxy는 Client ID Metadata Document를 가져오는 연결을 HTTP CONNECT 프록시(Smokescreen)를 거쳐 맺고, 그 프록시의
// 설정 파일을 만든다.
package proxy

import (
	"bufio"
	"cmp"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"time"

	"github.com/onprem-hipster-timer/auth/internal/clientid/internal/address"
	"github.com/onprem-hipster-timer/auth/internal/clientid/internal/doh"
)

// MaxAddresses는 한 이름에서 터널을 시도하는 주소 수의 상한이다.
const MaxAddresses = 4

// Dialer는 문서 주소에 프록시를 거쳐 TLS로 연결한다. 호스트 이름을 ResolverURL이 있으면 그 DNS over HTTPS 주소로만, 없으면
// Resolver로 풀고, 풀이 결과의 주소를 하나씩 address.Check로 확인해 받는 주소에만 Proxy에 CONNECT 터널(<IP>:<Port>)을 연 뒤
// 그 위에서 호스트 이름으로 TLS 연결을 맺는다. 프록시는 같은 IP 주소를 다시 확인한다.
type Dialer struct {
	Options
	// Net은 프록시에 연결하는 Dialer다. Timeout까지 프록시의 CONNECT 응답을 기다린다.
	Net *net.Dialer
	// HandshakeTimeout은 TLS 연결을 맺는 시간의 상한이다.
	HandshakeTimeout time.Duration
	// doh는 ResolverURL에 묻는 Client다. ResolverURL이 비어 있으면 nil이다.
	doh *doh.Client
}

// New는 opts로 연결하는 Dialer다. 프록시 연결과 CONNECT 응답은 connectTimeout, TLS 연결은 handshakeTimeout까지 기다린다.
func New(opts Options, connectTimeout, handshakeTimeout time.Duration) *Dialer {
	d := &Dialer{Options: opts.withDefaults(), Net: &net.Dialer{Timeout: connectTimeout}}
	d.HandshakeTimeout = handshakeTimeout
	if d.ResolverURL != "" {
		d.doh = doh.New(d.ResolverURL, d.RootCAs, d.Resolver, connectTimeout)
	}
	return d
}

// lookup은 host를 끝에 점을 붙인 이름 그대로 푼다. 검색 도메인을 붙이지 않는다.
func (d *Dialer) lookup(ctx context.Context, host string) ([]netip.Addr, error) {
	if d.doh != nil {
		return d.doh.LookupNetIP(ctx, host)
	}
	resolver := d.Resolver
	if resolver == nil {
		resolver = net.DefaultResolver
	}
	return resolver.LookupNetIP(ctx, "ip", host+".")
}

// Accepted는 host를 풀어 얻은 주소 중 받는 주소(address.Check)다. 하나도 없으면 address.ErrRefused를 담은 오류다.
func (d *Dialer) Accepted(ctx context.Context, host string) ([]netip.AddrPort, error) {
	ips, err := d.lookup(ctx, host)
	if err != nil {
		return nil, err
	}
	var accepted []netip.AddrPort
	for _, ip := range ips {
		target := netip.AddrPortFrom(ip.Unmap(), d.Port)
		if address.Check(target, d.Port, d.AllowLoopback) == nil {
			accepted = append(accepted, target)
		}
	}
	if len(accepted) == 0 {
		return nil, errors.Join(address.ErrRefused, errors.New("받는 주소가 없음: "+host))
	}
	return accepted, nil
}

// TLSConfig는 host에 연결하는 TLS 설정이다. TLS 1.2 이상으로 서버 인증서를 host 이름으로 확인한다.
func (d *Dialer) TLSConfig(host string) *tls.Config {
	return &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: d.RootCAs, ServerName: host}
}

// DialTLSContext는 addr(호스트:포트)의 호스트에 연결한다(http.Transport.DialTLSContext). addr의 포트는 쓰지 않고 Port로 연결한다.
// 받는 주소가 없거나 프록시가 시도한 주소를 모두 거부하면 address.ErrRefused를 담은 오류다. 받는 주소로 터널을 열지 못하면
// 다음 주소를 MaxAddresses개까지 시도하고, TLS 연결에 실패하면 다른 주소를 시도하지 않는다.
func (d *Dialer) DialTLSContext(ctx context.Context, _, addr string) (net.Conn, error) {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	targets, err := d.Accepted(ctx, host)
	if err != nil {
		return nil, err
	}
	var refused, failed error
	for _, target := range targets[:min(len(targets), MaxAddresses)] {
		conn, err := d.connect(ctx, target)
		switch {
		case err == nil:
			return d.handshake(ctx, conn, host)
		case errors.Is(err, address.ErrRefused):
			refused = errors.Join(refused, err)
		default:
			failed = errors.Join(failed, err)
		}
	}
	return nil, cmp.Or(failed, refused)
}

// handshake는 conn 위에서 host와 TLS 연결을 맺는다. 실패하면 conn을 닫는다.
func (d *Dialer) handshake(ctx context.Context, conn net.Conn, host string) (net.Conn, error) {
	ctx, cancel := context.WithTimeout(ctx, d.HandshakeTimeout)
	defer cancel()
	tlsConn := tls.Client(conn, d.TLSConfig(host))
	if err := tlsConn.HandshakeContext(ctx); err != nil {
		_ = conn.Close()
		return nil, err
	}
	return tlsConn, nil
}

// connect는 프록시에 연결해 target으로 가는 CONNECT 터널을 연다. 프록시에 연결하고 응답을 받기까지 Net.Timeout까지 기다린다.
// 프록시가 407로 답하면(프록시가 연결하지 않는 주소) address.ErrRefused를 담은 오류다.
func (d *Dialer) connect(ctx context.Context, target netip.AddrPort) (net.Conn, error) {
	ctx, cancel := context.WithTimeout(ctx, d.Net.Timeout)
	defer cancel()
	conn, err := d.Net.DialContext(ctx, "tcp", d.Proxy)
	if err != nil {
		return nil, err
	}
	stop := context.AfterFunc(ctx, func() { _ = conn.SetDeadline(time.Unix(1, 0)) })
	code, status, err := exchange(conn, target.String())
	if !stop() {
		err = errors.Join(err, ctx.Err())
	}
	switch {
	case err != nil:
	case code == http.StatusProxyAuthRequired:
		err = errors.Join(address.ErrRefused, errors.New("프록시가 연결하지 않는 주소: "+target.String()))
	case code != http.StatusOK:
		err = errors.New("프록시의 CONNECT 응답: " + status)
	}
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	return conn, nil
}

// exchange는 conn에 target으로 가는 CONNECT 요청을 보내고 응답의 상태 코드와 상태 줄을 읽는다. 터널의 첫 바이트는 TLS
// 서버가 보내므로 응답 헤더 뒤에 읽힌 바이트는 없다.
func exchange(conn net.Conn, target string) (code int, status string, err error) {
	if _, err := fmt.Fprintf(conn, "CONNECT %s HTTP/1.1\r\nHost: %s\r\n\r\n", target, target); err != nil {
		return 0, "", err
	}
	resp, err := http.ReadResponse(bufio.NewReader(conn), &http.Request{Method: http.MethodConnect})
	if err != nil {
		return 0, "", err
	}
	_ = resp.Body.Close()
	return resp.StatusCode, resp.Status, nil
}
