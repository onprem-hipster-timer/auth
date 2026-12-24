package clientid

import "github.com/onprem-hipster-timer/auth/internal/clientid/internal/urlshape"

// LoopbackScheme은 루프백 http 주소의 앞부분이다.
const LoopbackScheme = urlshape.LoopbackScheme

// LoopbackParts는 uri가 루프백 http 주소이면 그 호스트(127.0.0.1, [::1], localhost 중 하나)와 포트 뒤의 경로다.
func LoopbackParts(uri string) (host, path string, ok bool) {
	return urlshape.LoopbackParts(uri)
}

// LoopbackOnly는 c의 redirect URI가 모두 루프백 http 주소이면 true다.
func (c Client) LoopbackOnly() bool {
	for _, r := range c.RedirectURIs {
		if !r.Loopback {
			return false
		}
	}
	return true
}

// AllowsRedirectURI는 인가 요청의 redirect_uri requested를 c가 받으면 true다. requested가 c의 redirect URI와 글자 그대로
// 같거나, 루프백 http 주소인 redirect URI와 호스트를 같은 글자로 적고 경로가 같으며 포트만 다른(없는 것 포함) 루프백 http
// 주소이면 받는다. 그 밖의 정규화는 하지 않는다.
func (c Client) AllowsRedirectURI(requested string) bool {
	host, path, loopback := LoopbackParts(requested)
	for _, r := range c.RedirectURIs {
		if r.URI == requested {
			return true
		}
		if loopback && r.Loopback {
			if h, p, _ := LoopbackParts(r.URI); h == host && p == path {
				return true
			}
		}
	}
	return false
}
