package policy

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"golang.org/x/net/http/httpguts"
)

// Content-Type 헤더의 소문자 이름.
const contentTypeHeader = "content-type"

// ClientAddressHeaders는 Kratos가 세션의 기기 정보(IP 주소, 위치)로 기록하는 요청 헤더의 소문자 이름이다.
// Envoy는 KratosForwardHeadersEnv에 지정하지 않은 이 헤더를 Kratos로 가는 요청에서 제거한다(internal/envoyconfig).
var ClientAddressHeaders = []string{
	"x-forwarded-for", "true-client-ip", "x-real-ip", "cf-connecting-ip", "cf-ipcity", "cf-ipcountry",
}

// ParseClientIPHeader는 클라이언트 주소를 담은 헤더 이름 설정을 읽어 소문자 이름을 돌려준다. 비어 있으면 빈 값이다.
// 헤더 이름으로 쓸 수 없는 값이나 가상 헤더(:로 시작)는 오류다.
func ParseClientIPHeader(value string) (string, error) {
	name := strings.ToLower(strings.TrimSpace(value))
	if name != "" && !httpguts.ValidHeaderFieldName(name) {
		return "", fmt.Errorf("헤더 이름이 아님: %q", value)
	}
	return name, nil
}

// ParseForwardHeaders는 쉼표로 나눈 헤더 이름 목록을 읽어 소문자 이름의 집합을 반환한다. 비어 있으면 빈 집합이다.
// ClientAddressHeaders에 없는 이름이나 빈 항목은 오류다.
func ParseForwardHeaders(value string) (map[string]bool, error) {
	names := map[string]bool{}
	if strings.TrimSpace(value) == "" {
		return names, nil
	}
	for _, item := range strings.Split(value, ",") {
		name := strings.ToLower(strings.TrimSpace(item))
		switch {
		case name == "":
			return nil, errors.New("빈 항목이 있음")
		case !slices.Contains(ClientAddressHeaders, name):
			return nil, fmt.Errorf("클라이언트 주소 헤더가 아님: %q", item)
		}
		names[name] = true
	}
	return names, nil
}
