package clientid

import (
	"net/netip"

	"github.com/onprem-hipster-timer/auth/internal/clientid/internal/address"
	"github.com/onprem-hipster-timer/auth/internal/clientid/internal/urlshape"
)

// 문서 주소의 모양(urlshape)의 상한.
const (
	MaxURLLength   = urlshape.MaxLength
	MaxHostLength  = urlshape.MaxHostLength
	MaxLabelLength = urlshape.MaxLabelLen
	MaxHostLabels  = urlshape.MaxLabels
)

// RefusedHostSuffixes는 문서 주소의 호스트가 이것으로 끝나면 문서를 가져오지 않는 접미사다(urlshape.RefusedSuffixes).
func RefusedHostSuffixes() []string {
	return urlshape.RefusedSuffixes()
}

// RefusedRanges는 문서와 키를 가져올 때 Smokescreen이 연결하지 않는 대역이다(ProxyConfig).
func RefusedRanges() []netip.Prefix {
	return address.Refused()
}
