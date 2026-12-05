package proxy

import (
	"crypto/x509"
	"net"

	"github.com/onprem-hipster-timer/auth/internal/clientid/internal/address"
	"github.com/onprem-hipster-timer/auth/internal/config/envvar"
)

// Options는 Dialer의 설정이다. 운영에서는 빈 값을 쓴다. 필드는 테스트에서만 정한다.
type Options struct {
	// AllowLoopback이면 루프백 주소에도 연결한다.
	AllowLoopback bool
	// Port는 연결하는 포트다. 0이면 443이다.
	Port uint16
	// RootCAs는 서버 인증서를 확인할 루트 인증서다. nil이면 시스템의 루트 인증서다.
	RootCAs *x509.CertPool
	// Resolver는 호스트 이름을 푸는 resolver다. nil이면 net.DefaultResolver다. ResolverURL이 있으면 그 주소의 호스트 이름만 푼다.
	Resolver *net.Resolver
	// ResolverURL은 문서 주소의 호스트 이름을 푸는 DNS over HTTPS 주소다. 비어 있으면 CLIENT_ID_METADATA_RESOLVER이고, 그것도
	// 비어 있으면 Resolver로 푼다.
	ResolverURL string
	// NewDomainResolverURL은 client_id 주소의 등록 가능 도메인을 묻는 DNS over HTTPS 주소다(oauthflow). 비어 있으면
	// CLIENT_ID_METADATA_NEW_DOMAIN_RESOLVER이고, 그것도 비어 있으면 묻지 않는다. Dialer는 쓰지 않는다.
	NewDomainResolverURL string
	// Proxy는 거치는 HTTP CONNECT 프록시의 호스트:포트다. 비어 있으면 CLIENT_ID_METADATA_PROXY다.
	Proxy string
}

// withDefaults는 비어 있는 Proxy를 CLIENT_ID_METADATA_PROXY로, ResolverURL을 CLIENT_ID_METADATA_RESOLVER로, 0인 Port를
// address.Port로 채운 설정이다.
func (o Options) withDefaults() Options {
	if o.Proxy == "" {
		o.Proxy = envvar.ClientIDMetadataProxy.Value()
	}
	if o.ResolverURL == "" {
		o.ResolverURL = envvar.ClientIDMetadataResolver.Value()
	}
	if o.Port == 0 {
		o.Port = address.Port
	}
	return o
}
