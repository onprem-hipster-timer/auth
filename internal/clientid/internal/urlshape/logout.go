package urlshape

// AllowsLogoutURI는 redirectURI를 등록한 클라이언트가 로그아웃 후 주소로 uri를 쓸 수 있으면 true다. 둘 다 CheckRedirectURI가 받는 https
// 주소이고 호스트와 포트가 같아야 한다. Hydra는 호스트와 포트가 redirect URI와 다른 로그아웃 후 주소를 등록하지 않는다.
func AllowsLogoutURI(redirectURI, uri string) bool {
	r, ok := parseURI(redirectURI, scheme)
	if !ok {
		return false
	}
	u, ok := parseURI(uri, scheme)
	return ok && validHost(u.Host) && u.Host == r.Host
}
