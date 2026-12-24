package urlshape

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

// MaxRedirectURILength는 redirect URI의 길이 상한이다.
const MaxRedirectURILength = 2048

// LoopbackScheme은 루프백 http 주소의 앞부분이다.
const LoopbackScheme = "http://" // NOSONAR go:S5332 루프백 redirect URI는 http 주소다(RFC 8252 7.3절).

// loopbackHosts는 루프백 http 주소의 호스트다. 글자 그대로 비교한다.
var loopbackHosts = []string{"127.0.0.1", "[::1]", "localhost"}

// CheckRedirectURI는 uri가 받는 redirect URI이면 루프백 http 주소인지 돌려준다. 받는 주소는 https 주소(parseURI를
// 통과하고 호스트가 validHost)와 루프백 http 주소(LoopbackParts)다.
func CheckRedirectURI(uri string) (bool, error) {
	if _, _, ok := LoopbackParts(uri); ok {
		return true, nil
	}
	if u, ok := parseURI(uri, "https://"); ok && validHost(u.Host) {
		return false, nil
	}
	return false, fmt.Errorf("받지 않는 redirect_uri %q", uri)
}

// parseURI는 uri가 prefix로 시작하고, MaxRedirectURILength바이트까지이며, 역슬래시, *, #, 사용자 정보가 없고, 구문 분석한
// 뒤 다시 적어도 같은 주소이면 그 URL이다. 제어 문자와 공백은 구문 분석이나 다시 적은 주소의 비교에서 걸러진다.
func parseURI(uri, prefix string) (*url.URL, bool) {
	if !strings.HasPrefix(uri, prefix) || len(uri) > MaxRedirectURILength || strings.ContainsAny(uri, `\*#`) {
		return nil, false
	}
	u, err := url.Parse(uri)
	if err != nil || u.User != nil || u.String() != uri {
		return nil, false
	}
	return u, true
}

// LoopbackParts는 uri가 루프백 http 주소이면 그 호스트와 경로다. 루프백 http 주소는 parseURI를 통과하는 http 주소이고,
// 호스트가 loopbackHosts 중 하나이며, 포트는 없거나 1~65535를 0으로 시작하지 않게 적은 수이고, 경로가 /로 시작하며
// 쿼리가 없다.
func LoopbackParts(uri string) (host, path string, ok bool) {
	u, ok := parseURI(uri, LoopbackScheme)
	if !ok || strings.Contains(uri, "?") {
		return "", "", false
	}
	path = uri[len(LoopbackScheme)+len(u.Host):]
	if !strings.HasPrefix(path, "/") {
		return "", "", false
	}
	for _, h := range loopbackHosts {
		port, hasPort := strings.CutPrefix(u.Host, h+":")
		if u.Host == h || hasPort && validPort(port) {
			return h, path, true
		}
	}
	return "", "", false
}

// validHost는 host가 소문자 ASCII 글자, 숫자, 하이픈으로 된 라벨을 점으로 이은 이름이고, 포트가 없거나 validPort이면
// true다. 빈 라벨(끝의 점 포함)과 IPv6 주소는 받지 않는다.
func validHost(host string) bool {
	name, port, hasPort := strings.Cut(host, ":")
	if hasPort && !validPort(port) {
		return false
	}
	for label := range strings.SplitSeq(name, ".") {
		if label == "" || strings.Trim(label, "abcdefghijklmnopqrstuvwxyz0123456789-") != "" {
			return false
		}
	}
	return true
}

// validPort는 port가 1~65535를 0으로 시작하지 않게 적은 수이면 true다.
func validPort(port string) bool {
	n, err := strconv.Atoi(port)
	return err == nil && n >= 1 && n <= 65535 && strconv.Itoa(n) == port
}
