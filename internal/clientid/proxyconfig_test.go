package clientid_test

import (
	"encoding/json"
	"maps"
	"net"
	"net/netip"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/clientid"
	"github.com/onprem-hipster-timer/auth/internal/clientid/internal/address"
	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// smokescreenConfig는 Smokescreen이 설정 파일에서 읽는 값 중 ProxyConfig가 정하는 것이다.
type smokescreenConfig struct {
	IP                          string   `json:"ip"`
	Port                        int      `json:"port"`
	ConnectTimeout              string   `json:"connect_timeout"`
	MaxConcurrentConnectTunnels int      `json:"max_concurrent_connect_tunnels"`
	ResolverAddresses           []string `json:"resolver_addresses"`
	DenyRanges                  []string `json:"deny_ranges"`
}

func readProxyConfig(t *testing.T) smokescreenConfig {
	t.Helper()
	var config smokescreenConfig
	require.NoError(t, json.Unmarshal(clientid.ProxyConfig(), &config))
	return config
}

// denies는 Smokescreen처럼 deny_ranges의 대역을 net.ParseCIDR로 읽어 ip가 그중 하나에 드는지 답한다.
func denies(t *testing.T, ranges []string, ip string) bool {
	t.Helper()
	addr := net.ParseIP(ip)
	require.NotNil(t, addr, ip)
	for _, r := range ranges {
		_, n, err := net.ParseCIDR(r)
		require.NoError(t, err, r)
		if n.Contains(addr) {
			return true
		}
	}
	return false
}

func TestProxyConfig(t *testing.T) {
	config := readProxyConfig(t)
	t.Run("프록시는 layout의 루프백 주소에서 받고 연결 시간과 동시 터널 수는 가져오기의 상한과 같다", func(t *testing.T) {
		assert.Equal(t, layout.ProxyHost, config.IP)
		assert.Equal(t, layout.ProxyPort, config.Port)
		d, err := time.ParseDuration(config.ConnectTimeout)
		require.NoError(t, err)
		assert.Equal(t, clientid.ConnectTimeout, d)
		assert.Equal(t, clientid.MaxConcurrentFetches, config.MaxConcurrentConnectTunnels)
	})
	t.Run("가져오기가 받지 않는 대역은 IPv4를 담은 IPv6 대역 하나 밖에는 모두 프록시도 연결하지 않는 대역이다", func(t *testing.T) {
		var want []string
		for _, p := range address.Refused() {
			if p != netip.MustParsePrefix("::ffff:0:0/96") {
				want = append(want, p.String())
			}
		}
		assert.ElementsMatch(t, want, config.DenyRanges)
	})
	t.Run("2000::/3 밖의 IPv6 주소는 프록시도 연결하지 않는다", func(t *testing.T) {
		for _, ip := range []string{"::", "::2", "1fff:ffff:ffff:ffff:ffff:ffff:ffff:ffff", "4000::", "7fff::1", "8000::", "ffff::1"} {
			assert.True(t, denies(t, config.DenyRanges, ip), ip)
		}
	})
	t.Run("받지 않는 IPv4 대역의 주소는 프록시도 연결하지 않는다", func(t *testing.T) {
		for _, ip := range []string{"0.1.2.3", "192.0.0.1", "192.0.2.1", "192.31.196.1", "192.52.193.1", "192.88.99.1",
			"192.175.48.1", "198.18.0.1", "198.51.100.1", "203.0.113.1", "240.0.0.1", "224.0.0.1"} {
			assert.True(t, denies(t, config.DenyRanges, ip), ip)
		}
	})
	t.Run("공개 IPv4, IPv6 주소는 프록시가 연결하는 주소다", func(t *testing.T) {
		for _, ip := range []string{"1.1.1.1", "8.8.8.8", "93.184.215.14", "223.255.255.255", "2606:4700::1111", "2a00:1450::1"} {
			assert.False(t, denies(t, config.DenyRanges, ip), ip)
		}
	})
	t.Run("설정 파일에는 ProxyConfig가 정하는 값만 있고 allow_ranges, most_specific_ip_rules는 없다", func(t *testing.T) {
		var keys map[string]any
		require.NoError(t, json.Unmarshal(clientid.ProxyConfig(), &keys))
		assert.ElementsMatch(t, []string{"ip", "port", "connect_timeout", "max_concurrent_connect_tunnels", "deny_ranges"},
			slices.Collect(maps.Keys(keys)))
	})
	t.Run("CLIENT_ID_METADATA_RESOLVER를 설정하면 호스트 이름을 policy 서비스가 질의를 받는 주소에만 묻는다", func(t *testing.T) {
		t.Setenv("CLIENT_ID_METADATA_RESOLVER", "https://dns.example.net/dns-query")
		with := readProxyConfig(t)
		assert.Equal(t, []string{"127.0.0.1:9003"}, with.ResolverAddresses)
		with.ResolverAddresses = nil
		assert.Equal(t, config, with, "다른 값은 같다")
	})
	t.Run("deny_ranges에는 같은 대역이 두 번 있지 않다", func(t *testing.T) {
		assert.Len(t, slices.Compact(slices.Sorted(slices.Values(config.DenyRanges))), len(config.DenyRanges))
	})
}
