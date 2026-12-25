package clientid

import (
	"net"
	"strconv"
	"strings"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// Listener는 문서와 클라이언트의 키를 요청하는 Envoy 클라이언트 정보 리스너(internal/config/envoyconfig)의 주소다.
func Listener() string {
	address := net.JoinHostPort(layout.ClientMetadataListenHost, strconv.Itoa(layout.ClientMetadataListenPort))
	return "http://" + address // NOSONAR go:S5332 같은 네트워크 네임스페이스의 루프백 주소다.
}

// ListenerURL은 uri(https://<호스트>[:포트]<경로>?<쿼리>)를 listener로 요청하는 주소(<listener>/<호스트>[:포트]<경로>?<쿼리>)다. 호스트는
// 소문자로 바꾸고 빈 경로는 /로 적으며, 그 밖은 글자 그대로다. uri가 비어 있으면 빈 문자열이다.
func ListenerURL(listener, uri string) string {
	rest, ok := strings.CutPrefix(uri, "https://")
	if !ok {
		return ""
	}
	end := strings.IndexAny(rest, "/?")
	if end < 0 {
		end = len(rest)
	}
	host, target := strings.ToLower(rest[:end]), rest[end:]
	if !strings.HasPrefix(target, "/") {
		target = "/" + target
	}
	return listener + "/" + host + target
}
