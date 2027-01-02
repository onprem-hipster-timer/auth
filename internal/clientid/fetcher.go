// Package clientid는 URL 모양의 OAuth client_id가 가리키는 Client ID Metadata Document를 가져오고(Fetcher), 가져온
// 문서를 클라이언트로 읽는다(Parse). draft-ietf-oauth-client-id-metadata-document를 따른다.
package clientid

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"time"

	"golang.org/x/sync/singleflight"

	"github.com/onprem-hipster-timer/auth/internal/adapter/outbound"
	"github.com/onprem-hipster-timer/auth/internal/clientid/internal/cache"
	"github.com/onprem-hipster-timer/auth/internal/clientid/internal/urlshape"
	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// 문서 하나를 가져오는 시간과 크기의 상한. ConnectTimeout은 Envoy가 프록시를 거쳐 문서 주소에 TLS로 연결하는 시간,
// FetchTimeout은 요청할 자리를 기다리는 시간을 포함한 전체다.
const (
	ConnectTimeout         = layout.ClientMetadataConnectTimeout
	FetchTimeout           = layout.ClientDocumentTimeout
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
const UserAgent = layout.ClientDocumentUserAgent

// Fetcher는 client_id 주소의 문서를 Envoy의 클라이언트 정보 리스너로 가져온다. 같은 주소를 동시에 가져오면 한 번만 요청해 결과를 나누고,
// 동시에 요청하는 문서는 MaxConcurrentFetches개, 1분 동안 요청하는 문서는 등록 가능 도메인마다 MaxFetchesPerDomainPerMinute개,
// 모두 합쳐 MaxFetchesPerMinute개까지다.
type Fetcher struct {
	// Trusted가 true를 돌려주는 client_id의 문서는 모두 합친 상한(MaxFetchesPerMinute)에 세지 않고, 그 상한에 닿았어도
	// 가져온다. 등록 가능 도메인의 상한은 그대로다. nil이면 모든 문서를 센다
	Trusted  func(clientID string) bool
	listener string
	http     *http.Client
	group    singleflight.Group
	slots    chan struct{}
	limit    *cache.Limit
}

// New는 문서를 listener(Envoy 클라이언트 정보 리스너의 주소, Listener)로 가져오는 Fetcher다. 리스너에는 요청마다
// 새로 연결하고, 프록시 환경 변수를 따르지 않으며, 응답 압축을 요청하지 않는다.
func New(listener string) *Fetcher {
	return &Fetcher{
		listener: listener,
		http: &http.Client{
			Transport: &http.Transport{
				DisableKeepAlives: true, DisableCompression: true, MaxResponseHeaderBytes: MaxResponseHeaderBytes,
			},
			CheckRedirect: outbound.NoRedirect,
		},
		slots: make(chan struct{}, MaxConcurrentFetches),
		limit: cache.NewLimit(MaxFetchesPerMinute, MaxFetchesPerDomainPerMinute, MaxTrackedDomains, time.Now),
	}
}

// Fetch는 clientID 주소의 문서를 가져온다. clientID는 받은 글자 그대로 요청 주소로 쓴다. 실패하면 *Error다.
// clientID가 urlshape.Check를 통과하지 못하면 요청 없이 ReasonInvalidURL이다.
//
// 요청은 Envoy의 클라이언트 정보 리스너로 보낸다(ListenerURL). Envoy가 문서 주소에 연결하지 못하면 503이나 504로 응답하므로 Transient인
// ReasonStatus이고, 리스너에 연결하지 못하거나 시간이 지나면 Transient인 ReasonUnreachable이다.
//
// 요청은 GET 하나이고 Accept, Accept-Encoding, User-Agent 외의 헤더, 쿠키, 인증 정보를 보내지 않는다. 리다이렉트는 따라가지 않는다.
// 200이 아닌 응답은 ReasonStatus이고 408, 429, 5xx만 Transient다. 같은 clientID를 이미 가져오는 중이면 그 결과를 함께 받는다.
// 1분 동안 요청한 문서가 등록 가능 도메인에서 MaxFetchesPerDomainPerMinute개, 또는 모두 합쳐 MaxFetchesPerMinute개에
// 닿았으면 요청 없이 Transient인 ReasonUnreachable이다. 도메인의 상한에 닿은 요청은 모두 합친 수에 세지 않는다.
// 호스트가 공개 접미사 자체여서 등록 가능 도메인을 정할 수 없으면 요청 없이 Transient가 아닌 ReasonUnreachable이다.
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
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ListenerURL(f.listener, clientID), http.NoBody)
	if err != nil {
		return Document{}, fail(ReasonInvalidURL, false, err)
	}
	req.Header = http.Header{
		"Accept": {"application/json"}, "Accept-Encoding": {"identity"}, "User-Agent": {UserAgent},
	}
	resp, err := f.http.Do(req)
	if err != nil {
		return Document{}, fail(ReasonUnreachable, true, err)
	}
	defer func() { _ = resp.Body.Close() }()
	return readResponse(resp)
}
