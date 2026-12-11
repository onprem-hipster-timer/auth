// Package oauthflow는 client_id가 https 주소인 클라이언트의 인가 요청과 토큰 요청을 Hydra로 넘기기 전에 다룬다. client_id
// 주소의 Client ID Metadata Document를 가져와 읽고(internal/clientid), redirect_uri를 확인하며, 문서와 같은 공개 클라이언트를
// Hydra 관리 API로 만들거나 바꾼다. 루프백 redirect URI는 Hydra 쪽에서 127.0.0.1 표기로 바꿔 쓴다.
package oauthflow

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sync/singleflight"

	"github.com/onprem-hipster-timer/auth/internal/adapter/outbound"
	"github.com/onprem-hipster-timer/auth/internal/clientid"
	"github.com/onprem-hipster-timer/auth/internal/clientid/clientconfig"
	"github.com/onprem-hipster-timer/auth/internal/clientid/internal/cache"
	"github.com/onprem-hipster-timer/auth/internal/clientid/internal/doh"
	"github.com/onprem-hipster-timer/auth/internal/clientid/internal/hydraclient"
	"github.com/onprem-hipster-timer/auth/internal/config/envvar"
	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// 문서와 Hydra 클라이언트를 기억하는 시간과 개수의 상한.
const (
	// MaxCacheAge는 읽은 문서를 다시 쓰는 시간의 상한이다.
	MaxCacheAge = 10 * time.Minute
	// MinCacheAge는 읽은 문서를 다시 쓰는 시간의 하한이다. 응답에 max-age가 없거나 no-store, no-cache가 있어도 이 시간 동안 쓴다.
	MinCacheAge = time.Minute
	// MaxCachedClients는 기억하는 문서와 Hydra 클라이언트 수의 상한이다.
	MaxCachedClients = 1000
)

// Hydra 관리 API 호출의 시간 상한.
const (
	HydraConnectTimeout  = 3 * time.Second
	HydraResponseTimeout = 5 * time.Second
)

// Owner는 이 패키지가 Hydra에 만드는 클라이언트의 owner다. owner가 다른 클라이언트는 바꾸지 않는다.
const Owner = "client-id-metadata-document"

// Error는 인가 요청을 Hydra로 넘기지 못한 까닭이다. Transient는 다시 시도하면 넘길 수도 있는 실패(문서나 Hydra에 연결하지 못함,
// 시간 초과, 5xx 응답)인지다. Error()는 기록에 남길 내용이다.
type Error struct {
	Transient bool
	err       error
}

func (e *Error) Error() string {
	if e.err == nil {
		return "인가 요청을 넘기지 못함"
	}
	return e.err.Error()
}

// Unwrap은 바탕 오류다.
func (e *Error) Unwrap() error { return e.err }

func refuse(err error) *Error { return &Error{err: err} }

// Service는 client_id가 https 주소인 요청을 다룬다. 읽은 문서는 응답의 max-age를 MinCacheAge와 MaxCacheAge 사이로 맞춘
// 시간 동안 다시 쓰고(cacheAge), 가져오지 못했거나 받지 않는 문서는 기억하지 않는다. Hydra 클라이언트는 문서를 새로 읽었을 때만 맞추고, 마지막으로 맞춘
// 값과 같으면 Hydra를 부르지 않는다.
type Service struct {
	settings clientconfig.Settings
	fetcher  *clientid.Fetcher
	// newDomains는 client_id 주소의 등록 가능 도메인을 묻는 Client다(newDomain). nil이면 묻지 않는다
	newDomains *doh.Client
	hydra      *hydraclient.Client
	clients    *cache.Cache[clientid.Client]
	synced     *cache.Cache[string]
	group      singleflight.Group
}

// New는 opts로 문서를 가져오고 hydraAdminURL(예: http://127.0.0.1:4445)의 Hydra 관리 API로 클라이언트를 맞추는 Service다.
// settings의 믿는 클라이언트는 문서를 모두 합친 상한에 세지 않고(clientid.Fetcher.Trusted), Hydra 클라이언트의 scope는
// settings.Scope다.
func New(opts clientid.Options, hydraAdminURL string, settings clientconfig.Settings) *Service {
	fetcher := clientid.New(opts)
	fetcher.Trusted = settings.IsTrusted
	return &Service{
		settings:   settings,
		fetcher:    fetcher,
		newDomains: newDomainClient(opts),
		hydra:      hydraclient.New(hydraAdminURL, outbound.NewClient(HydraConnectTimeout, HydraResponseTimeout)),
		clients:    cache.New[clientid.Client](MaxCachedClients, time.Now),
		synced:     cache.New[string](MaxCachedClients, time.Now),
	}
}

// FromEnv는 CLIENT_ID_METADATA_ENABLED를 켰으면 clientconfig.FromEnv의 설정에 issuer를 더해 만든 NewLocal이고, 껐으면 nil이다.
// 값을 사용할 수 없으면(끈 경우 포함) 이유를 한 줄로 적은 오류를 반환한다.
func FromEnv(issuer string) (*Service, error) {
	enabled, err := envvar.ClientIDMetadataEnabled.Bool()
	if err != nil {
		return nil, fmt.Errorf("%s를 읽을 수 없음: %w", envvar.ClientIDMetadataEnabled.Name, err)
	}
	settings, err := clientconfig.FromEnv()
	if err != nil || !enabled {
		return nil, err
	}
	settings.Issuer = issuer
	return NewLocal(settings), nil
}

// NewLocal은 운영 설정(빈 clientid.Options)과 settings로 문서를 가져오고 같은 네트워크 네임스페이스의 Hydra 관리 API
// (layout.HydraAdminHost:layout.HydraAdminPort)로 클라이언트를 맞추는 Service다.
func NewLocal(settings clientconfig.Settings) *Service {
	hydraAdmin := net.JoinHostPort(layout.HydraAdminHost, strconv.Itoa(layout.HydraAdminPort))
	return New(clientid.Options{}, "http://"+hydraAdmin, settings) // NOSONAR go:S5332 같은 네트워크 네임스페이스의 루프백 주소다.
}

// Status는 Authorize, AuthorizeForm이 돌려준 err에 답할 HTTP 상태다. 다시 시도하면 넘길 수도 있는 실패는 503, 그 밖에는 400이다.
func Status(err error) int {
	if e := (*Error)(nil); errors.As(err, &e) && e.Transient {
		return http.StatusServiceUnavailable
	}
	return http.StatusBadRequest
}

// isURL은 id가 문서 주소로 다룰 client_id인지다.
func isURL(id string) bool { return strings.HasPrefix(id, "https://") }

// client는 id의 문서를 읽은 클라이언트다. 기억한 문서가 없으면 가져와 읽고, 등록 가능 도메인을 물은 결과(newDomain)와 함께
// Hydra 클라이언트를 맞춘 뒤 기억한다. 같은 id를
// 동시에 다루면 한 번만 한다.
func (s *Service) client(ctx context.Context, id string) (clientid.Client, error) {
	if c, ok := s.clients.Get(id); ok {
		return c, nil
	}
	v, err, _ := s.group.Do(id, func() (any, error) {
		doc, err := s.fetcher.Fetch(ctx, id)
		if err == nil {
			var c clientid.Client
			if c, err = clientid.Parse(id, doc.Body); err == nil {
				if err = s.sync(ctx, c, s.newDomain(ctx, id)); err == nil {
					s.clients.Put(id, c, cacheAge(doc.MaxAge))
					return c, nil
				}
			}
		}
		return nil, documentError(id, err)
	})
	if err != nil {
		return clientid.Client{}, err
	}
	return v.(clientid.Client), nil
}

// cacheAge는 max-age가 maxAge인 문서를 다시 쓰는 시간이다. MinCacheAge에서 MaxCacheAge 사이로 맞춘다.
func cacheAge(maxAge time.Duration) time.Duration {
	return min(max(maxAge, MinCacheAge), MaxCacheAge)
}

// documentError는 id의 문서를 가져오거나 읽거나 Hydra 클라이언트를 맞추지 못한 오류 err의 Error다.
func documentError(id string, err error) error {
	var e *Error
	if errors.As(err, &e) {
		return &Error{Transient: e.Transient, err: fmt.Errorf("client_id %q: %w", id, e.err)}
	}
	var docErr *clientid.Error
	if errors.As(err, &docErr) {
		return &Error{Transient: docErr.Transient, err: fmt.Errorf("client_id %q: %w: %w", id, err, errors.Unwrap(docErr))}
	}
	return &Error{err: fmt.Errorf("client_id %q: %w", id, err)}
}
