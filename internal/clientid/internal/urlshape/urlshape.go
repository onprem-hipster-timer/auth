// Package urlshape는 URL 모양의 client_id가 Client ID Metadata Document를 가져올 주소로 쓸 수 있는 모양인지 확인한다.
// 주소를 정규화하지 않고 받은 글자 그대로 확인한다.
package urlshape

import (
	"errors"
	"net/url"
	"strings"
)

// client_id 주소의 길이 상한.
const (
	MaxLength     = 2048
	MaxHostLength = 253
	MaxLabelLen   = 63
)

const scheme = "https://"

// refusedSuffixes는 호스트 이름이 이것으로 끝나면 받지 않는 접미사다.
var refusedSuffixes = []string{
	".localhost", ".local", ".internal", ".lan", ".home.arpa", ".onion", ".test", ".invalid", ".example", ".arpa",
}

// Check는 clientID가 아래 모양이면 nil이다.
//
//   - https://로 시작하고, 2048자까지이며, 구문 분석한 뒤 다시 적은 주소가 clientID와 같다.
//   - 사용자 정보, 쿼리(? 하나만 있는 것 포함), 프래그먼트(# 하나만 있는 것 포함), 포트(: 뒤가 빈 것 포함)가 없다.
//   - 호스트는 소문자 ASCII 글자, 숫자, 하이픈으로 된 라벨 둘 이상이고 IP 주소 모양이 아니다(checkHost).
//   - 경로가 있고 /가 아니다. . 이나 .. 세그먼트, %2f, %5c, %2e(대소문자 무관), 역슬래시, 제어 문자, 공백이 없다.
func Check(clientID string) error {
	if !strings.HasPrefix(clientID, scheme) {
		return errors.New("https://로 시작하지 않음")
	}
	if len(clientID) > MaxLength {
		return errors.New("주소가 너무 김")
	}
	for i := range len(clientID) {
		if c := clientID[i]; c <= ' ' || c == 0x7f || c == '\\' {
			return errors.New("제어 문자, 공백 또는 역슬래시가 있음")
		}
	}
	if strings.ContainsAny(clientID, "?#") {
		return errors.New("쿼리나 프래그먼트가 있음")
	}
	u, err := url.Parse(clientID)
	if err != nil {
		return errors.New("구문 분석할 수 없음")
	}
	if u.User != nil {
		return errors.New("사용자 정보가 있음")
	}
	if u.String() != clientID {
		return errors.New("다시 적은 주소가 같지 않음")
	}
	if strings.Contains(u.Host, ":") {
		return errors.New("호스트에 포트나 IPv6 주소가 있음")
	}
	if err := checkHost(u.Host); err != nil {
		return err
	}
	return checkPath(clientID[len(scheme)+len(u.Host):])
}

// checkHost는 host가 소문자 LDH 라벨 둘 이상이고, 253자까지, 라벨마다 1~63자이며 하이픈으로 시작하거나 끝나지 않고,
// 마지막 라벨이 수가 아니고, refusedSuffixes로 끝나지 않으면 nil이다. xn-- 라벨은 그대로 받는다.
func checkHost(host string) error {
	if len(host) > MaxHostLength {
		return errors.New("호스트가 너무 김")
	}
	labels := strings.Split(host, ".")
	if len(labels) < 2 {
		return errors.New("호스트의 라벨이 하나뿐임")
	}
	for _, label := range labels {
		if len(label) == 0 || len(label) > MaxLabelLen || label[0] == '-' || label[len(label)-1] == '-' {
			return errors.New("호스트 라벨의 길이나 하이픈 위치가 맞지 않음")
		}
		for i := range len(label) {
			if c := label[i]; (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '-' {
				return errors.New("호스트에 소문자, 숫자, 하이픈이 아닌 글자가 있음")
			}
		}
	}
	if isNumber(labels[len(labels)-1]) {
		return errors.New("호스트가 IP 주소 모양임")
	}
	for _, suffix := range refusedSuffixes {
		if strings.HasSuffix(host, suffix) {
			return errors.New("받지 않는 접미사로 끝나는 호스트임")
		}
	}
	return nil
}

// isNumber는 label이 10진수, 또는 0x 뒤에 16진수(없어도 됨)만 오는 수 모양이면 true다.
// 이런 라벨로 끝나는 호스트는 URL 구문 분석기에 따라 IPv4 주소로 읽힌다(8진수는 10진수 모양에 들어간다).
func isNumber(label string) bool {
	digits := "0123456789"
	if rest, ok := strings.CutPrefix(label, "0x"); ok {
		label, digits = rest, "0123456789abcdef"
		if label == "" {
			return true
		}
	}
	return strings.Trim(label, digits) == ""
}

// checkPath는 경로 path가 있고 /가 아니며, . 이나 .. 세그먼트와 %2f, %5c, %2e(대소문자 무관)가 없으면 nil이다.
func checkPath(path string) error {
	if path == "" || path == "/" {
		return errors.New("경로가 없음")
	}
	for segment := range strings.SplitSeq(path, "/") {
		if segment == "." || segment == ".." {
			return errors.New("경로에 . 이나 .. 세그먼트가 있음")
		}
	}
	lower := strings.ToLower(path)
	for _, encoded := range []string{"%2f", "%5c", "%2e"} {
		if strings.Contains(lower, encoded) {
			return errors.New("경로에 인코딩된 /, \\, . 이 있음")
		}
	}
	return nil
}
