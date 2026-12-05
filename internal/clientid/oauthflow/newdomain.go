package oauthflow

import (
	"context"
	"errors"
	"net/url"

	"golang.org/x/net/publicsuffix"

	"github.com/onprem-hipster-timer/auth/internal/clientid"
	"github.com/onprem-hipster-timer/auth/internal/clientid/internal/doh"
	"github.com/onprem-hipster-timer/auth/internal/config/envvar"
)

// MetadataNewDomain은 Hydra 클라이언트의 metadata 중 client_id 주소의 등록 가능 도메인을 최근 등록한 도메인으로 보는지
// (NewDomainYes, NewDomainNo, NewDomainUnknown) 적는 키다. 인가 서비스가 읽는다.
const MetadataNewDomain = "new_domain"

// MetadataNewDomain의 값.
const (
	// NewDomainYes는 NewDomainResolverURL이 등록 가능 도메인에 사용할 수 있는 주소로 답하지 않았다는 뜻이다.
	NewDomainYes = "yes"
	// NewDomainNo는 NewDomainResolverURL이 등록 가능 도메인에 사용할 수 있는 주소로 답했다는 뜻이다.
	NewDomainNo = "no"
	// NewDomainUnknown은 NewDomainResolverURL이 없거나, 묻지 못했다는 뜻이다.
	NewDomainUnknown = "unknown"
)

// newDomainClient는 opts.NewDomainResolverURL(비어 있으면 CLIENT_ID_METADATA_NEW_DOMAIN_RESOLVER)에 묻는 Client다. 둘 다
// 비어 있으면 nil이다.
func newDomainClient(opts clientid.Options) *doh.Client {
	endpoint := opts.NewDomainResolverURL
	if endpoint == "" {
		endpoint = envvar.ClientIDMetadataNewDomainResolver.Value()
	}
	if endpoint == "" {
		return nil
	}
	return doh.New(endpoint, opts.RootCAs, opts.Resolver, clientid.ConnectTimeout)
}

// newDomain은 client_id id 주소의 등록 가능 도메인을 newDomains에 A, AAAA로 물은 결과다. 이름에 주소가 없다는 답이나
// 0.0.0.0, ::만 있는 답은 NewDomainYes, 다른 주소가 있으면 NewDomainNo다. newDomains가 없거나, 등록 가능 도메인을 정할 수
// 없거나, 묻지 못하면(시간 초과, 오류 응답) NewDomainUnknown이다.
func (s *Service) newDomain(ctx context.Context, id string) string {
	if s.newDomains == nil {
		return NewDomainUnknown
	}
	u, err := url.Parse(id)
	if err != nil {
		return NewDomainUnknown
	}
	domain, err := publicsuffix.EffectiveTLDPlusOne(u.Hostname())
	if err != nil {
		return NewDomainUnknown
	}
	addrs, err := s.newDomains.LookupNetIP(ctx, domain)
	switch {
	case errors.Is(err, doh.ErrNoAddress):
		return NewDomainYes
	case err != nil:
		return NewDomainUnknown
	}
	for _, a := range addrs {
		if !a.Unmap().IsUnspecified() {
			return NewDomainNo
		}
	}
	return NewDomainYes
}
