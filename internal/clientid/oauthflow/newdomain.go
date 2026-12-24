package oauthflow

import (
	"context"
	"errors"
	"net/url"

	"github.com/onprem-hipster-timer/auth/internal/clientid/internal/doh"
	"github.com/onprem-hipster-timer/auth/internal/config/envvar"
	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// MetadataNewDomain은 Hydra 클라이언트의 metadata 중 client_id 주소의 호스트를 최근 등록한 도메인의 이름으로 보는지
// (NewDomainYes, NewDomainNo, NewDomainUnknown) 적는 키다. 인가 서비스가 읽는다.
const MetadataNewDomain = "new_domain"

// MetadataNewDomain의 값.
const (
	// NewDomainYes는 CLIENT_ID_METADATA_NEW_DOMAIN_RESOLVER가 client_id 주소의 호스트에 사용할 수 있는 주소로 답하지 않았다는 뜻이다.
	NewDomainYes = "yes"
	// NewDomainNo는 CLIENT_ID_METADATA_NEW_DOMAIN_RESOLVER가 client_id 주소의 호스트에 사용할 수 있는 주소로 답했다는 뜻이다.
	NewDomainNo = "no"
	// NewDomainUnknown은 CLIENT_ID_METADATA_NEW_DOMAIN_RESOLVER가 없거나, 묻지 못했다는 뜻이다.
	NewDomainUnknown = "unknown"
)

// newDomainClient는 Envoy의 DNS over HTTPS 리스너를 거쳐 CLIENT_ID_METADATA_NEW_DOMAIN_RESOLVER에 묻는 Client다. 그 변수가 비어 있으면
// nil이다.
func newDomainClient() *doh.Client {
	if envvar.ClientIDMetadataNewDomainResolver.Value() == "" {
		return nil
	}
	return doh.New(doh.Listener(layout.DoHNewDomainResolverPath), layout.DoHTimeout)
}

// newDomain은 client_id id 주소의 호스트를 NewDomains에 A, AAAA로 물은 결과다. 문서를 받을 때 주소를 얻은 이름이므로, 등록 가능
// 도메인 자체에 주소가 없는 도메인도 최근 등록한 도메인으로 보지 않는다. 이름에 주소가 없다는 답이나 0.0.0.0, ::만 있는 답은
// NewDomainYes, 다른 주소가 있으면 NewDomainNo다. NewDomains가 없거나 묻지 못하면(시간 초과, 오류 응답) NewDomainUnknown이다.
func (s *Service) newDomain(ctx context.Context, id string) string {
	if s.NewDomains == nil {
		return NewDomainUnknown
	}
	u, err := url.Parse(id)
	if err != nil {
		return NewDomainUnknown
	}
	addrs, err := s.NewDomains.LookupNetIP(ctx, u.Hostname())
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
