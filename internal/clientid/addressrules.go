package clientid

import (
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
