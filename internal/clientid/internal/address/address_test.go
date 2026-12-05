package address_test

import (
	"net/netip"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/onprem-hipster-timer/auth/internal/clientid/internal/address"
)

// IANA IPv4, IPv6 Special-Purpose Address Registry의 항목과 더해서 받지 않는 블록.
var (
	ianaV4 = []string{
		"0.0.0.0/8", "0.0.0.0/32", "10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8", "169.254.0.0/16", "172.16.0.0/12",
		"192.0.0.0/24", "192.0.0.0/29", "192.0.0.8/32", "192.0.0.9/32", "192.0.0.10/32", "192.0.0.170/32",
		"192.0.0.171/32", "192.0.2.0/24", "192.31.196.0/24", "192.52.193.0/24", "192.88.99.0/24", "192.88.99.2/32",
		"192.168.0.0/16", "192.175.48.0/24", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "240.0.0.0/4",
		"255.255.255.255/32",
	}
	extraV4 = []string{"224.0.0.0/4"}
	ianaV6  = []string{
		"::1/128", "::/128", "::ffff:0:0/96", "64:ff9b::/96", "64:ff9b:1::/48", "100::/64", "100:0:0:1::/64",
		"2001::/23", "2001::/32", "2001:1::1/128", "2001:1::2/128", "2001:1::3/128", "2001:2::/48", "2001:3::/32",
		"2001:4:112::/48", "2001:10::/28", "2001:20::/28", "2001:30::/28", "2001:db8::/32", "2002::/16",
		"2620:4f:8000::/48", "3fff::/20", "5f00::/16", "fc00::/7", "fe80::/10",
	}
	// 2000::/3 밖의 블록.
	extraV6 = []string{"::/3", "4000::/2", "8000::/1"}
)

// lastAddr는 p의 마지막 주소다.
func lastAddr(p netip.Prefix) netip.Addr {
	b := p.Masked().Addr().As16()
	start := 0
	if p.Addr().Is4() {
		start = 96
	}
	for i := start + p.Bits(); i < 128; i++ {
		b[i/8] |= 0x80 >> (i % 8)
	}
	a := netip.AddrFrom16(b)
	if p.Addr().Is4() {
		return a.Unmap()
	}
	return a
}

func at(addr string) netip.AddrPort {
	return netip.AddrPortFrom(netip.MustParseAddr(addr), address.Port)
}

func TestCheckRefusesEveryBlock(t *testing.T) {
	var blocks []string
	for _, list := range [][]string{ianaV4, extraV4, ianaV6, extraV6} {
		blocks = append(blocks, list...)
	}
	for _, block := range blocks {
		p := netip.MustParsePrefix(block)
		addrs := []netip.Addr{p.Masked().Addr(), lastAddr(p)}
		if p.Addr().Is4() {
			// IPv4를 담은 IPv6 주소
			addrs = append(addrs, netip.AddrFrom16(lastAddr(p).As16()))
		}
		for _, addr := range addrs {
			t.Run(block+"의 "+addr.String()+"에는 연결하지 않는다", func(t *testing.T) {
				assert.ErrorIs(t, address.Check(netip.AddrPortFrom(addr, address.Port), address.Port, false), address.ErrRefused)
			})
		}
	}
}

func TestCheckAllowsNeighbors(t *testing.T) {
	allowed := []string{
		"1.0.0.0", "9.255.255.255", "11.0.0.0", "100.63.255.255", "100.128.0.0", "126.255.255.255", "128.0.0.0",
		"169.253.255.255", "169.255.0.0", "172.15.255.255", "172.32.0.0", "191.255.255.255", "192.0.1.0", "192.0.1.255",
		"192.0.3.0", "192.31.195.255", "192.31.197.0", "192.52.192.255", "192.52.194.0", "192.88.98.255", "192.88.100.0",
		"192.167.255.255", "192.169.0.0", "192.175.47.255", "192.175.49.0", "198.17.255.255", "198.20.0.0",
		"198.51.99.255", "198.51.101.0", "203.0.112.255", "203.0.114.0", "223.255.255.255",
		"2000::", "2000:ffff:ffff:ffff:ffff:ffff:ffff:ffff", "2001:200::", "2001:db7:ffff:ffff:ffff:ffff:ffff:ffff",
		"2001:db9::", "2001:ffff:ffff:ffff:ffff:ffff:ffff:ffff", "2003::", "2620:4f:7fff:ffff:ffff:ffff:ffff:ffff",
		"2620:4f:8001::", "3ffe:ffff:ffff:ffff:ffff:ffff:ffff:ffff", "3fff:1000::", "3fff:ffff:ffff:ffff:ffff:ffff:ffff:ffff",
		"::ffff:1.0.0.0",
	}
	for _, addr := range allowed {
		t.Run("받지 않는 블록 바로 바깥의 "+addr+"에는 443 포트로 연결한다", func(t *testing.T) {
			assert.NoError(t, address.Check(at(addr), address.Port, false))
		})
	}
}

func TestCheckPortAndOptions(t *testing.T) {
	t.Run("443이 아닌 포트에는 연결하지 않는다", func(t *testing.T) {
		for _, port := range []uint16{0, 80, 442, 444, 8443} {
			assert.ErrorIs(t, address.Check(netip.AddrPortFrom(netip.MustParseAddr("1.0.0.0"), port), address.Port, false), address.ErrRefused)
		}
	})
	t.Run("포트를 정하면 그 포트에만 연결한다", func(t *testing.T) {
		assert.NoError(t, address.Check(netip.AddrPortFrom(netip.MustParseAddr("1.0.0.0"), 8443), 8443, false))
		assert.ErrorIs(t, address.Check(at("1.0.0.0"), 8443, false), address.ErrRefused)
	})
	t.Run("루프백을 허용하면 루프백 주소에만 연결하고 다른 블록은 그대로 막는다", func(t *testing.T) {
		for _, addr := range []string{"127.0.0.1", "127.255.255.255", "::1", "::ffff:127.0.0.1"} {
			assert.NoError(t, address.Check(at(addr), address.Port, true), addr)
		}
		for _, addr := range []string{"10.0.0.1", "0.0.0.0", "::", "fe80::1", "169.254.0.1"} {
			assert.ErrorIs(t, address.Check(at(addr), address.Port, true), address.ErrRefused, addr)
		}
	})
	t.Run("영역이 붙은 IPv6 주소와 빈 주소에는 연결하지 않는다", func(t *testing.T) {
		assert.ErrorIs(t, address.Check(at("2003::1%eth0"), address.Port, false), address.ErrRefused)
		assert.ErrorIs(t, address.Check(at("fe80::1%eth0"), address.Port, false), address.ErrRefused)
		assert.ErrorIs(t, address.Check(netip.AddrPort{}, address.Port, false), address.ErrRefused)
	})
}

func TestRefused(t *testing.T) {
	t.Run("받지 않는 대역 목록은 IANA 항목과 더해서 받지 않는 블록 전부이고 다른 대역이 없다", func(t *testing.T) {
		var want []netip.Prefix
		for _, list := range [][]string{ianaV4, extraV4, ianaV6, extraV6} {
			for _, block := range list {
				want = append(want, netip.MustParsePrefix(block))
			}
		}
		assert.ElementsMatch(t, want, address.Refused())
	})
	t.Run("2000::/3 밖의 블록과 2000::/3은 IPv6 주소 전부를 겹치지 않게 나눈다", func(t *testing.T) {
		parts := []netip.Prefix{netip.MustParsePrefix("2000::/3")}
		for _, block := range extraV6 {
			parts = append(parts, netip.MustParsePrefix(block))
		}
		var size uint64
		for i, p := range parts {
			size += 1 << (64 - p.Bits())
			for _, q := range parts[i+1:] {
				assert.False(t, p.Overlaps(q), "%s와 %s", p, q)
			}
		}
		// 앞 64비트로 센 블록 크기의 합이 2^64이다
		assert.Zero(t, size)
	})
	t.Run("목록의 대역 중 하나에 드는 주소만 받지 않는다", func(t *testing.T) {
		refused := address.Refused()
		for _, addr := range []string{"1.0.0.0", "10.0.0.1", "8.8.8.8", "198.18.0.1", "2000::", "1fff::1", "2606:4700::1", "fe80::1", "4000::1"} {
			a := netip.MustParseAddr(addr)
			inList := slices.ContainsFunc(refused, func(p netip.Prefix) bool { return p.Contains(a) })
			assert.Equal(t, inList, address.Check(at(addr), address.Port, false) != nil, addr)
		}
	})
}
