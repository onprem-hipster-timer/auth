package policy

import (
	"fmt"
	"strings"

	"golang.org/x/net/http/httpguts"
)

// Content-Type 헤더의 소문자 이름.
const contentTypeHeader = "content-type"

// ParseClientIPHeader는 클라이언트 주소를 담은 헤더 이름 설정을 읽어 소문자 이름을 돌려준다. 비어 있으면 빈 값이다.
// 헤더 이름으로 쓸 수 없는 값이나 가상 헤더(:로 시작)는 오류다.
func ParseClientIPHeader(value string) (string, error) {
	name := strings.ToLower(strings.TrimSpace(value))
	if name != "" && !httpguts.ValidHeaderFieldName(name) {
		return "", fmt.Errorf("헤더 이름이 아님: %q", value)
	}
	return name, nil
}
