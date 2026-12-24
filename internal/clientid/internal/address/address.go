// Package address는 Client ID Metadata Document와 클라이언트의 키를 가져올 때 연결하지 않는 IP 주소의 대역이다.
package address

import (
	"net/netip"
	"slices"
)

// refusedV4는 IANA IPv4 Special-Purpose Address Registry의 모든 항목(전역 도달 가능으로 표시된 것 포함)과
// 멀티캐스트, 예약 블록이다.
var refusedV4 = prefixes(
	"0.0.0.0/8", "0.0.0.0/32", "10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8", "169.254.0.0/16", "172.16.0.0/12",
	"192.0.0.0/24", "192.0.0.0/29", "192.0.0.8/32", "192.0.0.9/32", "192.0.0.10/32", "192.0.0.170/32", "192.0.0.171/32",
	"192.0.2.0/24", "192.31.196.0/24", "192.52.193.0/24", "192.88.99.0/24", "192.88.99.2/32", "192.168.0.0/16",
	"192.175.48.0/24", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "240.0.0.0/4", "255.255.255.255/32",
	"224.0.0.0/4",
)

// outsideGlobalV6는 전역 유니캐스트(2000::/3) 밖의 IPv6 주소 전부다.
var outsideGlobalV6 = prefixes("::/3", "4000::/2", "8000::/1")

// refusedV6는 IANA IPv6 Special-Purpose Address Registry의 모든 항목이다. 2000::/3 밖의 항목은 outsideGlobalV6에도 든다.
var refusedV6 = prefixes(
	"::1/128", "::/128", "::ffff:0:0/96", "64:ff9b::/96", "64:ff9b:1::/48", "100::/64", "100:0:0:1::/64",
	"2001::/23", "2001::/32", "2001:1::1/128", "2001:1::2/128", "2001:1::3/128", "2001:2::/48", "2001:3::/32",
	"2001:4:112::/48", "2001:10::/28", "2001:20::/28", "2001:30::/28", "2001:db8::/32", "2002::/16",
	"2620:4f:8000::/48", "3fff::/20", "5f00::/16", "fc00::/7", "fe80::/10",
)

// Refused는 연결하지 않는 대역 전부다. refusedV4, refusedV6, outsideGlobalV6 순서다.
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
