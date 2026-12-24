// Package doh는 호스트 이름을 정한 DNS over HTTPS(RFC 8484) 주소에 묻고(LookupNetIP), UDP로 받은 DNS 질의를 그 주소로
// 넘긴다(Forward).
package doh

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/dns/dnsmessage"

	"github.com/onprem-hipster-timer/auth/internal/adapter/outbound"
)

// MediaType은 DNS over HTTPS 요청과 응답 본문의 미디어 타입이다.
const MediaType = "application/dns-message"

// MaxResponseBytes는 읽는 응답 본문의 상한이다. 주소 질의 하나의 답에 넉넉하고 DNS 메시지 상한(65535바이트)보다 훨씬 작다.
const MaxResponseBytes = 4096

// idleTimeout은 질의가 없는 연결을 열어 두는 시간이다. 지나면 닫아 묻는 이름이 없는 동안 통신하지 않는다.
const idleTimeout = 10 * time.Second

// MaxResponseHeaderBytes는 읽는 응답 헤더의 상한이다.
const MaxResponseHeaderBytes = 16 << 10

// ErrNoAddress는 이름에 주소가 없다는 답(NXDOMAIN, 또는 질의한 이름과 타입의 레코드가 없는 응답)이다.
var ErrNoAddress = errors.New("DNS over HTTPS 응답에 이름의 주소가 없음")

// Client는 정한 주소에 DNS over HTTPS로 A, AAAA를 묻는다. 요청은 프록시를 거치지 않는다. 주소는 운영자가 정한 한 곳이고
// 사설 대역에 있을 수 있어, 그 대역에 연결하지 않는 프록시(Smokescreen)를 거치지 않는다.
type Client struct {
	endpoint string
	err      error
	http     *http.Client
	timeout  time.Duration
}

// CheckURL은 raw가 DNS over HTTPS 주소로 쓸 수 있는 모양(https, 호스트가 있고 사용자 정보와 프래그먼트가 없음)이면 nil이다.
func CheckURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Fragment != "" ||
		strings.Contains(raw, "#") {
		return errors.New("사용자 정보, 프래그먼트가 없는 https 주소가 아님")
	}
	return nil
}

// New는 endpoint에 묻는 Client다. 질의 하나(연결, TLS, 응답)는 timeout까지 기다린다. 서버 인증서는 roots로 확인하고(nil이면
// 시스템의 루트 인증서), endpoint의 호스트 이름은 resolver로 푼다(nil이면 net.DefaultResolver). endpoint가 CheckURL을
// 통과하지 못하면 모든 질의가 실패한다.
func New(endpoint string, roots *x509.CertPool, resolver *net.Resolver, timeout time.Duration) *Client {
	transport := &http.Transport{
		Proxy:                  nil,
		DialContext:            (&net.Dialer{Timeout: timeout, Resolver: resolver}).DialContext,
		TLSClientConfig:        &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: roots},
		TLSHandshakeTimeout:    timeout,
		ResponseHeaderTimeout:  timeout,
		IdleConnTimeout:        idleTimeout,
		MaxResponseHeaderBytes: MaxResponseHeaderBytes,
		DisableCompression:     true,
		ForceAttemptHTTP2:      true,
	}
	return &Client{
		endpoint: endpoint, err: CheckURL(endpoint), timeout: timeout,
		http: &http.Client{Transport: transport, CheckRedirect: outbound.NoRedirect},
	}
}

// LookupNetIP는 host(끝 점 없음)를 끝에 점을 붙인 이름 그대로 A와 AAAA로 묻고 답의 주소를 A, AAAA 순서로 돌려준다. 두 질의는
// 함께 timeout까지 기다린다. 어느 한 질의라도 실패하면(NXDOMAIN 제외) 오류이고, 두 질의 모두 주소가 없으면 ErrNoAddress를 담은 오류다.
func (c *Client) LookupNetIP(ctx context.Context, host string) ([]netip.Addr, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	types := []dnsmessage.Type{dnsmessage.TypeA, dnsmessage.TypeAAAA}
	answers := make([][]netip.Addr, len(types))
	errs := make([]error, len(types))
	var wg sync.WaitGroup
	for i, qtype := range types {
		wg.Go(func() { answers[i], errs[i] = c.query(ctx, host, qtype) })
	}
	wg.Wait()
	var addrs []netip.Addr
	var failed error
	for i, err := range errs {
		if err != nil && !errors.Is(err, ErrNoAddress) {
			failed = errors.Join(failed, err)
		}
		addrs = append(addrs, answers[i]...)
	}
	switch {
	case failed != nil:
		return nil, failed
	case len(addrs) == 0:
		return nil, fmt.Errorf("%w: %s", ErrNoAddress, host)
	}
	return addrs, nil
}

// query는 host의 qtype 질의 하나를 보내고 답의 주소를 돌려준다.
func (c *Client) query(ctx context.Context, host string, qtype dnsmessage.Type) ([]netip.Addr, error) {
	q, msg, err := build(host, qtype)
	if err != nil {
		return nil, err
	}
	body, err := c.exchange(ctx, msg)
	if err != nil {
		return nil, err
	}
	return parse(body, q)
}

// exchange는 DNS 메시지 msg를 POST로 보내고 답의 DNS 메시지를 돌려준다. POST는 질의를 요청 주소에 담지 않는다.
func (c *Client) exchange(ctx context.Context, msg []byte) ([]byte, error) {
	if c.err != nil {
		return nil, c.err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(msg))
	if err != nil {
		return nil, err
	}
	req.Header = http.Header{"Content-Type": {MediaType}, "Accept": {MediaType}}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, errors.New("DNS over HTTPS 응답 상태: " + resp.Status)
	}
	if mediaType, _, err := mime.ParseMediaType(resp.Header.Get("Content-Type")); err != nil || mediaType != MediaType {
		return nil, errors.New("DNS over HTTPS 응답의 Content-Type이 " + MediaType + "가 아님")
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, MaxResponseBytes+1))
	if err != nil {
		return nil, err
	}
	if len(body) > MaxResponseBytes {
		return nil, errors.New("DNS over HTTPS 응답이 너무 큼")
	}
	return body, nil
}
