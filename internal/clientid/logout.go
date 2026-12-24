package clientid

import (
	"slices"

	"github.com/onprem-hipster-timer/auth/internal/clientid/internal/urlshape"
)

// postLogoutRedirectURIs는 post_logout_redirect_uris 중 redirects에 대해 받는 주소(urlshape.AllowsLogoutURI)다. 그 밖의 항목이
// 있어도 로그인은 할 수 있도록 문서를 거부하지 않고 항목만 버린다.
func (m members) postLogoutRedirectURIs(redirects []RedirectURI) ([]string, error) {
	declared, _, err := m.list("post_logout_redirect_uris")
	if err != nil {
		return nil, err
	}
	var out []string
	for _, uri := range declared {
		allowed := slices.ContainsFunc(redirects, func(r RedirectURI) bool { return urlshape.AllowsLogoutURI(r.URI, uri) })
		if allowed && !slices.Contains(out, uri) {
			out = append(out, uri)
		}
	}
	return out, nil
}
