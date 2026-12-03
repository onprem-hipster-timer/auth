package cluster

import (
	"net"
	"net/url"
	"strconv"

	clusterv3 "github.com/envoyproxy/go-control-plane/envoy/config/cluster/v3"
	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	tlsv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/transport_sockets/tls/v3"
	matcherv3 "github.com/envoyproxy/go-control-plane/envoy/type/matcher/v3"

	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig/internal/typedconfig"
)

// systemCAFile은 Envoy 이미지의 CA 인증서 묶음이다. https 주소의 인증서를 이것으로 확인한다.
const systemCAFile = "/etc/ssl/certs/ca-certificates.crt"

// URL은 u(http 또는 https 주소)의 호스트와 포트로 가는 name 클러스터다. 호스트가 IP가 아니면 DNS로 찾는다. https이면 TLS로
// 연결하고 systemCAFile로 인증서와 호스트 이름을 확인한다.
func URL(name string, u *url.URL) *clusterv3.Cluster {
	port := u.Port()
	if port == "" {
		port = map[string]string{"http": "80", "https": "443"}[u.Scheme]
	}
	n, _ := strconv.ParseUint(port, 10, 16)
	c := Static(name, u.Hostname(), uint32(n))
	if net.ParseIP(u.Hostname()) == nil {
		c.ClusterDiscoveryType = &clusterv3.Cluster_Type{Type: clusterv3.Cluster_LOGICAL_DNS}
	}
	if u.Scheme == "https" {
		c.TransportSocket = &corev3.TransportSocket{
			Name: "envoy.transport_sockets.tls",
			ConfigType: &corev3.TransportSocket_TypedConfig{TypedConfig: typedconfig.Any(&tlsv3.UpstreamTlsContext{
				Sni: u.Hostname(),
				CommonTlsContext: &tlsv3.CommonTlsContext{ValidationContextType: &tlsv3.CommonTlsContext_ValidationContext{
					ValidationContext: &tlsv3.CertificateValidationContext{
						TrustedCa: &corev3.DataSource{Specifier: &corev3.DataSource_Filename{Filename: systemCAFile}},
						MatchTypedSubjectAltNames: []*tlsv3.SubjectAltNameMatcher{{
							SanType: tlsv3.SubjectAltNameMatcher_DNS,
							Matcher: &matcherv3.StringMatcher{MatchPattern: &matcherv3.StringMatcher_Exact{Exact: u.Hostname()}},
						}},
					},
				}},
			}),
			}}
	}
	return c
}
