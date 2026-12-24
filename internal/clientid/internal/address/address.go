// Package address는 Client ID Metadata Document를 가져올 때 연결하는 IP 주소와 포트를 확인한다.
package address

import (
	"errors"
	"net/netip"
	"slices"
)

// Port는 https 주소에 포트가 없을 때 연결하는 포트다.
const Port = 443

// ErrRefused는 연결하지 않는 주소라는 뜻이다.
var ErrRefused = errors.New("연결하지 않는 주소")

// refusedV4는 IANA IPv4 Special-Purpose Address Registry의 모든 항목(전역 도달 가능으로 표시된 것 포함)과
// 멀티캐스트, 예약 블록이다.
var refusedV4 = prefixes(
	"0.0.0.0/8", "0.0.0.0/32", "10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8", "169.254.0.0/16", "172.16.0.0/12",
	"192.0.0.0/24", "192.0.0.0/29", "192.0.0.8/32", "192.0.0.9/32", "192.0.0.10/32", "192.0.0.170/32", "192.0.0.171/32",
	"192.0.2.0/24", "192.31.196.0/24", "192.52.193.0/24", "192.88.99.0/24", "192.88.99.2/32", "192.168.0.0/16",
	"192.175.48.0/24", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "240.0.0.0/4", "255.255.255.255/32",
	"224.0.0.0/4",
)

// globalV6는 연결하는 IPv6 주소의 범위(전역 유니캐스트)다.
var globalV6 = netip.MustParsePrefix("2000::/3")

// outsideGlobalV6는 globalV6 밖의 IPv6 주소 전부다.
var outsideGlobalV6 = prefixes("::/3", "4000::/2", "8000::/1")

// refusedV6는 IANA IPv6 Special-Purpose Address Registry의 모든 항목이다. 2000::/3 밖의 항목은 globalV6로도 걸러진다.
var refusedV6 = prefixes(
	"::1/128", "::/128", "::ffff:0:0/96", "64:ff9b::/96", "64:ff9b:1::/48", "100::/64", "100:0:0:1::/64",
	"2001::/23", "2001::/32", "2001:1::1/128", "2001:1::2/128", "2001:1::3/128", "2001:2::/48", "2001:3::/32",
	"2001:4:112::/48", "2001:10::/28", "2001:20::/28", "2001:30::/28", "2001:db8::/32", "2002::/16",
	"2620:4f:8000::/48", "3fff::/20", "5f00::/16", "fc00::/7", "fe80::/10",
)

// Refused는 Check가 받지 않는 대역 전부다. refusedV4, refusedV6, outsideGlobalV6 순서다.
func Refused() []netip.Prefix {
	return slices.Concat(refusedV4, refusedV6, outsideGlobalV6)
}

func prefixes(s ...string) []netip.Prefix {
	p := make([]netip.Prefix, len(s))
	for i, v := range s {
		p[i] = netip.MustParsePrefix(v)
	}
	return p
}

// Check는 ap에 연결해도 되면 nil, 아니면 ErrRefused다. 포트는 port여야 하고, IPv4를 담은 IPv6 주소는 그 IPv4 주소로 본다.
// IPv4는 refusedV4에 들지 않아야 하고, IPv6는 globalV6 안에 있고 refusedV6에 들지 않아야 한다. 영역(zone)이 붙은 IPv6
// 주소는 받지 않는다. allowLoopback이면 루프백 주소(127.0.0.0/8, ::1)를 받는다.
func Check(ap netip.AddrPort, port uint16, allowLoopback bool) error {
	addr := ap.Addr().Unmap()
	if ap.Port() != port || !addr.IsValid() {
		return ErrRefused
	}
	if allowLoopback && addr.IsLoopback() {
		return nil
	}
	refused := refusedV4
	if addr.Is6() {
		if !globalV6.Contains(addr) {
			return ErrRefused
		}
		refused = refusedV6
	}
	for _, p := range refused {
		if p.Contains(addr) {
			return ErrRefused
		}
	}
	return nil
}
