// Package doh는 Envoy의 DNS over HTTPS 리스너(internal/config/envoyconfig)를 거쳐 호스트 이름을 DNS over HTTPS(RFC 8484) 주소에
// 묻고(LookupNetIP), UDP로 받은 DNS 질의를 그 주소로 넘긴다(Forward).
package doh

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/dns/dnsmessage"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// MediaType은 DNS over HTTPS 요청과 응답 본문의 미디어 타입이다.
const MediaType = "application/dns-message"

// ErrNoAddress는 이름에 주소가 없다는 답(NXDOMAIN, 또는 질의한 이름과 타입의 레코드가 없는 응답)이다.
var ErrNoAddress = errors.New("DNS over HTTPS 응답에 이름의 주소가 없음")

// CheckURL은 raw가 DNS over HTTPS 주소로 쓸 수 있는 모양(https, 호스트가 있고 사용자 정보와 프래그먼트가 없음)이면 nil이다.
func CheckURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Fragment != "" ||
		strings.Contains(raw, "#") {
		return errors.New("사용자 정보, 프래그먼트가 없는 https 주소가 아님")
	}
	return nil
}

// Listener는 Envoy DNS over HTTPS 리스너의 주소에 path(layout.DoHResolverPath, layout.DoHNewDomainResolverPath)를 붙인 것이다.
func Listener(path string) string {
	address := net.JoinHostPort(layout.DoHListenHost, strconv.Itoa(layout.DoHListenPort))
	return "http://" + address + path // NOSONAR go:S5332 같은 네트워크 네임스페이스의 루프백 주소다.
}

// Client는 endpoint(Listener)로 A, AAAA를 묻는다. resolver에 연결하고 인증서와 응답 크기를 확인하는 것은 Envoy가 한다.
type Client struct {
	endpoint string
	http     *http.Client
	timeout  time.Duration
}

// New는 endpoint에 묻는 Client다. 질의 하나는 timeout까지 기다린다. 리스너에는 질의마다 새로 연결하고, 프록시 환경 변수를 따르지 않으며,
// 응답 압축을 요청하지 않는다.
func New(endpoint string, timeout time.Duration) *Client {
	transport := &http.Transport{DisableKeepAlives: true, DisableCompression: true}
	return &Client{endpoint: endpoint, timeout: timeout, http: &http.Client{Transport: transport}}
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
	return io.ReadAll(resp.Body)
}
