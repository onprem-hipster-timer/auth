package urlshape

import (
	"errors"
	"strings"
)

// CheckKeysURI는 uri가 https 주소이고(parseURI), 호스트가 공개된 이름의 모양이며(checkName, 대소문자는 가리지 않음), 포트가 없거나
// validPort이면 nil이다. client_id와 달리 쿼리, 포트, 루트 경로를 받고 호스트의 라벨 수를 제한하지 않는다.
func CheckKeysURI(uri string) error {
	u, ok := parseURI(uri, scheme)
	if !ok {
		return errors.New("https 주소가 아니거나 받지 않는 글자, 사용자 정보, 프래그먼트가 있음")
	}
	name, port, hasPort := strings.Cut(strings.ToLower(u.Host), ":")
	if hasPort && !validPort(port) {
		return errors.New("포트가 1~65535가 아님")
	}
	return checkName(name)
}
