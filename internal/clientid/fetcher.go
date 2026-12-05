// Package clientid는 URL 모양의 OAuth client_id가 가리키는 Client ID Metadata Document를 가져오고(Fetcher), 가져온
// 문서를 클라이언트로 읽는다(Parse). draft-ietf-oauth-client-id-metadata-document를 따른다.
package clientid

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"syscall"
	"time"

	"golang.org/x/sync/singleflight"

	"github.com/onprem-hipster-timer/auth/internal/adapter/outbound"
	"github.com/onprem-hipster-timer/auth/internal/clientid/internal/address"
	"github.com/onprem-hipster-timer/auth/internal/clientid/internal/urlshape"
)

// 문서 하나를 가져오는 시간과 크기의 상한.
const (
	ConnectTimeout         = 3 * time.Second
	TLSHandshakeTimeout    = 3 * time.Second
	ResponseHeaderTimeout  = 3 * time.Second
	FetchTimeout           = 5 * time.Second
	MaxResponseHeaderBytes = 16 << 10
	MaxBodyBytes           = 5 << 10
	// MaxConcurrentFetches는 동시에 가져오는 문서 수의 상한이다.
	MaxConcurrentFetches = 16
)

// UserAgent는 문서 요청의 User-Agent다.
const UserAgent = "client-id-metadata-fetcher"

// Options는 Fetcher의 설정이다. 운영에서는 빈 값을 쓴다. 나머지 필드는 테스트에서만 정한다.
type Options struct {
	// AllowLoopback이면 루프백 주소에도 연결한다.
	AllowLoopback bool
	// Port는 연결하는 포트다. 0이면 443이다.
	Port uint16
	// RootCAs는 서버 인증서를 확인할 루트 인증서다. nil이면 시스템의 루트 인증서다.
	RootCAs *x509.CertPool
	// Resolver는 호스트 이름을 푸는 resolver다. nil이면 net.DefaultResolver다.
	Resolver *net.Resolver
}

// dialer는 연결할 주소마다 address.Check를 거치는 Dialer다. 이름 풀이 결과의 주소를 하나씩 시도하며, 시도하는 주소마다
// 연결하기 전에 확인하고 받지 않는 주소는 건너뛴다.
func (o Options) dialer() *net.Dialer {
	port := o.port()
	return &net.Dialer{
		Timeout:  ConnectTimeout,
		Resolver: o.Resolver,
		Control: func(_, addr string, _ syscall.RawConn) error {
			ap, err := netip.ParseAddrPort(addr)
			if err != nil {
				return errors.Join(address.ErrRefused, err)
			}
			return address.Check(ap, port, o.AllowLoopback)
		},
	}
}

func (o Options) port() uint16 {
	if o.Port == 0 {
		return address.Port
	}
	return o.Port
}

// Fetcher는 client_id 주소에서 문서를 가져온다. 같은 주소를 동시에 가져오면 한 번만 요청해 결과를 나누고,
// 동시에 요청하는 문서는 MaxConcurrentFetches개까지다.
type Fetcher struct {
	opts   Options
	dialer *net.Dialer
	group  singleflight.Group
	slots  chan struct{}
}

// New는 opts로 문서를 가져오는 Fetcher다.
func New(opts Options) *Fetcher {
	return &Fetcher{opts: opts, dialer: opts.dialer(), slots: make(chan struct{}, MaxConcurrentFetches)}
}

// transport는 문서 하나를 가져오는 데만 쓰는 Transport다. 가져올 때마다 새로 만들어 연결을 다시 쓰지 않는다.
// 프록시 환경 변수를 따르지 않고, 응답 압축을 요청하지 않으며, TLS 1.2 이상으로 서버 인증서를 확인한다.
func (f *Fetcher) transport() *http.Transport {
	port := strconv.Itoa(int(f.opts.port()))
	return &http.Transport{
		Proxy: nil,
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, _, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, err
			}
			// 끝에 점을 붙인 이름으로 풀어 resolver의 검색 도메인을 붙이지 않는다.
			return f.dialer.DialContext(ctx, network, net.JoinHostPort(host+".", port))
		},
		TLSClientConfig:        &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: f.opts.RootCAs},
		TLSHandshakeTimeout:    TLSHandshakeTimeout,
		ResponseHeaderTimeout:  ResponseHeaderTimeout,
		MaxResponseHeaderBytes: MaxResponseHeaderBytes,
		DisableCompression:     true,
	}
}

// Fetch는 clientID 주소의 문서를 가져온다. clientID는 받은 글자 그대로 요청 주소로 쓴다. 실패하면 *Error다.
// clientID가 urlshape.Check를 통과하지 못하면 이름 풀이나 연결 없이 ReasonInvalidURL이다.
//
// 요청은 GET 하나이고 Accept, User-Agent 외의 헤더, 쿠키, 인증 정보를 보내지 않는다. 리다이렉트는 따라가지 않는다.
// 200이 아닌 응답은 ReasonStatus이고 5xx만 Transient다. 같은 clientID를 이미 가져오는 중이면 그 결과를 함께 받는다.
// ctx가 끝나면 기다리기를 그만두고 Transient인 ReasonUnreachable이다. 함께 받는 다른 호출의 요청은 이어진다.
func (f *Fetcher) Fetch(ctx context.Context, clientID string) (Document, error) {
	if err := urlshape.Check(clientID); err != nil {
		return Document{}, fail(ReasonInvalidURL, false, err)
	}
	result := f.group.DoChan(clientID, func() (any, error) {
		return f.fetch(context.WithoutCancel(ctx), clientID)
	})
	select {
	case r := <-result:
		if r.Err != nil {
			return Document{}, r.Err
		}
		doc := r.Val.(Document)
		doc.Body = bytes.Clone(doc.Body)
		return doc, nil
	case <-ctx.Done():
		return Document{}, fail(ReasonUnreachable, true, ctx.Err())
	}
}

// fetch는 clientID의 문서를 한 번 요청한다. 요청할 자리를 기다리는 시간을 포함해 FetchTimeout까지 기다리고, 그 안에
// 자리가 나지 않으면 Transient인 ReasonUnreachable이다.
func (f *Fetcher) fetch(ctx context.Context, clientID string) (Document, error) {
	ctx, cancel := context.WithTimeout(ctx, FetchTimeout)
	defer cancel()
	select {
	case f.slots <- struct{}{}:
		defer func() { <-f.slots }()
	case <-ctx.Done():
		return Document{}, fail(ReasonUnreachable, true, ctx.Err())
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, clientID, http.NoBody)
	if err != nil {
		return Document{}, fail(ReasonInvalidURL, false, err)
	}
	req.Header = http.Header{"Accept": {"application/json"}, "User-Agent": {UserAgent}}
	transport := f.transport()
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, CheckRedirect: outbound.NoRedirect}
	resp, err := client.Do(req)
	if err != nil {
		return Document{}, fail(ReasonUnreachable, !errors.Is(err, address.ErrRefused), err)
	}
	defer func() { _ = resp.Body.Close() }()
	return readResponse(resp)
}
