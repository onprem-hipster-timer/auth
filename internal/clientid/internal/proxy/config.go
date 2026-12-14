package proxy

import (
	"encoding/json"
	"time"

	"github.com/onprem-hipster-timer/auth/internal/clientid/internal/address"
	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// Config는 Smokescreen의 설정 파일(--config-file)이다. Smokescreen은 이 JSON을 YAML로 읽는다.
// layout.ProxyHost:layout.ProxyPort에서 받고, 연결은 connectTimeout까지 기다리며, CONNECT 터널은 동시에 maxTunnels개까지 연다.
// address.Refused의 대역은 모두 연결하지 않는 대역(deny_ranges)으로 둔다. 다만 IPv4를 담은 IPv6 대역(::ffff:0:0/96)은 넣지
// 않는다. Smokescreen은 이 대역을 IPv4 주소 전부로 보고, IPv4를 담은 IPv6 주소는 그 IPv4 주소로 확인한다.
func Config(connectTimeout time.Duration, maxTunnels int) []byte {
	config := smokescreenConfig{
		IP:                          layout.ProxyHost,
		Port:                        layout.ProxyPort,
		ConnectTimeout:              connectTimeout.String(),
		MaxConcurrentConnectTunnels: maxTunnels,
	}
	for _, p := range address.Refused() {
		if p.Addr().Is4In6() {
			continue
		}
		config.DenyRanges = append(config.DenyRanges, p.String())
	}
	out, _ := json.MarshalIndent(config, "", "  ") // 문자열, 정수, 문자열 목록만 담아 실패하지 않는다
	return append(out, '\n')
}
