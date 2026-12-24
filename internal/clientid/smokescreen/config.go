// Package smokescreen은 문서와 클라이언트의 키를 가져오는 연결이 거치는 Smokescreen의 설정 파일을 만들고(Config), Smokescreen의 DNS
// 질의를 CLIENT_ID_METADATA_RESOLVER에 넘긴다(ListenResolver).
package smokescreen

import (
	"encoding/json"
	"net"
	"strconv"

	"github.com/onprem-hipster-timer/auth/internal/clientid"
	"github.com/onprem-hipster-timer/auth/internal/config/envvar"
	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// Config는 문서와 클라이언트의 키를 가져오는 연결이 거치는 Smokescreen의 설정 파일(--config-file)이다. Smokescreen은 이 JSON을
// YAML로 읽는다. layout.ProxyHost:ProxyPort에서 받고, 연결은 clientid.ConnectTimeout까지 기다리며, CONNECT 터널은 동시에
// clientid.MaxConcurrentFetches개까지 연다. CLIENT_ID_METADATA_RESOLVER를 설정했으면 호스트 이름을 ListenResolver의 주소로만 푼다.
//
// RefusedRanges의 대역은 모두 연결하지 않는 대역(deny_ranges)으로 둔다. 다만 IPv4를 담은 IPv6 대역(::ffff:0:0/96)은 넣지 않는다.
// Smokescreen은 이 대역을 IPv4 주소 전부로 보고, IPv4를 담은 IPv6 주소는 그 IPv4 주소로 확인한다.
func Config() []byte {
	config := file{
		IP:                          layout.ProxyHost,
		Port:                        layout.ProxyPort,
		ConnectTimeout:              clientid.ConnectTimeout.String(),
		MaxConcurrentConnectTunnels: clientid.MaxConcurrentFetches,
	}
	if envvar.ClientIDMetadataResolver.Value() != "" {
		config.ResolverAddresses = []string{net.JoinHostPort(layout.ResolverHost, strconv.Itoa(layout.ResolverPort))}
	}
	for _, p := range RefusedRanges() {
		if !p.Addr().Is4In6() {
			config.DenyRanges = append(config.DenyRanges, p.String())
		}
	}
	out, _ := json.MarshalIndent(config, "", "  ") // 문자열, 정수, 문자열 목록만 담아 실패하지 않는다
	return append(out, '\n')
}
