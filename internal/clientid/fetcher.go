// Package clientid는 URL 모양의 OAuth client_id가 가리키는 Client ID Metadata Document를 가져오고(Fetcher), 가져온
// 문서를 클라이언트로 읽는다(Parse). draft-ietf-oauth-client-id-metadata-document를 따른다.
package clientid

import (
	"bytes"
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"golang.org/x/sync/singleflight"

	"github.com/onprem-hipster-timer/auth/internal/adapter/outbound"
	"github.com/onprem-hipster-timer/auth/internal/clientid/internal/address"
	"github.com/onprem-hipster-timer/auth/internal/clientid/internal/cache"
	"github.com/onprem-hipster-timer/auth/internal/clientid/internal/proxy"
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
	// MaxFetchesPerMinute는 모든 요청을 합쳐 1분 동안 새로 가져오는 문서 수의 상한이다. 받은 문서는 60초 이상 다시 쓰므로
	// 클라이언트 60개가 1분 안에 처음 오는 경우까지 받는다.
	MaxFetchesPerMinute = 60
	// MaxFetchesPerDomainPerMinute는 등록 가능 도메인 하나(하위 도메인 모두 합쳐)에서 1분 동안 새로 가져오는 문서 수의 상한이다.
	// 한 도메인의 클라이언트 몇 개가 1분 안에 처음 와도 받고, 하위 도메인을 바꿔 가며 가져오는 문서는 곧 막는다.
	MaxFetchesPerDomainPerMinute = 10
	// MaxTrackedDomains는 MaxFetchesPerDomainPerMinute를 세는 도메인 수의 상한이다. 넘으면 오래 쓰지 않은 도메인부터 버린다.
	MaxTrackedDomains = 1000
)

// UserAgent는 문서 요청의 User-Agent다.
const UserAgent = "client-id-metadata-fetcher"

// Fetcher는 client_id 주소에서 문서를 가져온다. 같은 주소를 동시에 가져오면 한 번만 요청해 결과를 나누고,
// 동시에 요청하는 문서는 MaxConcurrentFetches개, 1분 동안 요청하는 문서는 등록 가능 도메인마다 MaxFetchesPerDomainPerMinute개,
// 모두 합쳐 MaxFetchesPerMinute개까지다.
type Fetcher struct {
	// Trusted가 true를 돌려주는 client_id의 문서는 모두 합친 상한(MaxFetchesPerMinute)에 세지 않고, 그 상한에 닿았어도
	// 가져온다. 등록 가능 도메인의 상한은 그대로다. nil이면 모든 문서를 센다
	Trusted func(clientID string) bool
	dialer  *proxy.Dialer
	group   singleflight.Group
	slots   chan struct{}
	limit   *cache.Limit
}

// New는 opts로 문서를 가져오는 Fetcher다.
func New(opts Options) *Fetcher {
	dialer := proxy.New(opts, ConnectTimeout, TLSHandshakeTimeout)
	return &Fetcher{
		dialer: dialer, slots: make(chan struct{}, MaxConcurrentFetches),
		limit: cache.NewLimit(MaxFetchesPerMinute, MaxFetchesPerDomainPerMinute, MaxTrackedDomains, time.Now),
	}
}

// errNotHTTPS는 https가 아닌 요청의 연결 오류다.
var errNotHTTPS = errors.New("https가 아닌 연결은 열지 않음")

// transport는 문서 하나를 가져오는 데만 쓰는 Transport다. 가져올 때마다 새로 만들어 연결을 다시 쓰지 않는다.
// 프록시 환경 변수를 따르지 않고, 응답 압축을 요청하지 않는다. https 연결은 dialer가 프록시를 거쳐 맺고, 그 밖의 연결은 열지 않는다.
func (f *Fetcher) transport() *http.Transport {
	return &http.Transport{
		Proxy:          nil,
		DialTLSContext: f.dialer.DialTLSContext,
		DialContext: func(context.Context, string, string) (net.Conn, error) {
			return nil, errNotHTTPS
		},
		ResponseHeaderTimeout:  ResponseHeaderTimeout,
		MaxResponseHeaderBytes: MaxResponseHeaderBytes,
		DisableCompression:     true,
	}
}

// Fetch는 clientID 주소의 문서를 가져온다. clientID는 받은 글자 그대로 요청 주소로 쓴다. 실패하면 *Error다.
// clientID가 urlshape.Check를 통과하지 못하면 이름 풀이나 연결 없이 ReasonInvalidURL이다.
//
// 연결은 언제나 프록시를 거친다. 이름 풀이 결과 중 받는 주소에만 프록시로 터널을 열고, 받는 주소가 없거나 프록시가 그 주소를
// 거부하면(407) Transient가 아닌 ReasonUnreachable이다.
//
// 요청은 GET 하나이고 Accept, User-Agent 외의 헤더, 쿠키, 인증 정보를 보내지 않는다. 리다이렉트는 따라가지 않는다.
// 200이 아닌 응답은 ReasonStatus이고 5xx만 Transient다. 같은 clientID를 이미 가져오는 중이면 그 결과를 함께 받는다.
// 1분 동안 요청한 문서가 등록 가능 도메인에서 MaxFetchesPerDomainPerMinute개, 또는 모두 합쳐 MaxFetchesPerMinute개에
// 닿았으면 이름 풀이나 연결 없이 Transient인 ReasonUnreachable이다. 도메인의 상한에 닿은 요청은 모두 합친 수에 세지 않는다.
// 호스트가 공개 접미사 자체여서 등록 가능 도메인을 정할 수 없으면 이름 풀이나 연결 없이 Transient가 아닌 ReasonUnreachable이다.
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
	if err := f.limit.Take(clientID, f.Trusted == nil || !f.Trusted(clientID)); err != nil {
		return Document{}, fail(ReasonUnreachable, errors.Is(err, cache.ErrLimit), err)
	}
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

// CheckKeysHost는 keysURI(Auth.KeysURI)의 호스트를 문서 주소의 호스트와 같은 이름 풀이로 풀어 받는 주소가 있는지 확인한다. 연결하지
// 않는다. 없거나 풀지 못하면 ReasonKeysHost이고, 풀지 못한 것만 Transient다. ConnectTimeout까지 기다린다. 키를 요청하는 연결의 주소는
// 프록시가 이름을 다시 풀어 확인한다.
func (f *Fetcher) CheckKeysHost(ctx context.Context, keysURI string) error {
	u, err := url.Parse(keysURI)
	if err != nil {
		return fail(ReasonKeysHost, false, err)
	}
	ctx, cancel := context.WithTimeout(ctx, ConnectTimeout)
	defer cancel()
	if _, err := f.dialer.Accepted(ctx, strings.ToLower(u.Hostname())); err != nil {
		return fail(ReasonKeysHost, !errors.Is(err, address.ErrRefused), err)
	}
	return nil
}
