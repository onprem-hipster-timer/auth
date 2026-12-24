package clientid

import (
	"net/netip"

	"github.com/onprem-hipster-timer/auth/internal/clientid/internal/address"
	"github.com/onprem-hipster-timer/auth/internal/clientid/internal/proxy"
	"github.com/onprem-hipster-timer/auth/internal/clientid/internal/urlshape"
)

// 문서 주소의 모양(urlshape)과 문서를 가져올 때 연결하는 주소(address, proxy)의 상한.
const (
	MaxURLLength   = urlshape.MaxLength
	MaxHostLength  = urlshape.MaxHostLength
	MaxLabelLength = urlshape.MaxLabelLen
	MaxHostLabels  = urlshape.MaxLabels
	// Port는 주소에 포트가 없을 때 연결하는 포트다. client_id 주소에는 포트가 없다.
	Port = address.Port
	// MaxAddresses는 이름 하나에서 연결을 시도하는 주소 수의 상한이다.
	MaxAddresses = proxy.MaxAddresses
)

// RefusedHostSuffixes는 문서 주소의 호스트가 이것으로 끝나면 문서를 가져오지 않는 접미사다(urlshape.RefusedSuffixes).
func RefusedHostSuffixes() []string {
	return urlshape.RefusedSuffixes()
}

// RefusedRanges는 문서를 가져올 때 연결하지 않는 대역이다(address.Refused).
func RefusedRanges() []netip.Prefix {
	return address.Refused()
}
