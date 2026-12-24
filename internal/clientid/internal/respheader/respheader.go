// Package respheader는 가져온 응답의 Content-Type과 Cache-Control 헤더 값을 읽는다.
package respheader

import (
	"mime"
	"strconv"
	"strings"
	"time"
)

// maxAgeLimit는 max-age 값의 상한이다. 더 큰 값은 이 값으로 읽는다(RFC 9111 1.2.2).
const maxAgeLimit = 1 << 31

// IsJSON은 Content-Type 값 v의 미디어 타입이 application/json이나 application/<이름>+json이면 true다.
func IsJSON(v string) bool {
	media, _, err := mime.ParseMediaType(v)
	if err != nil {
		return false
	}
	subtype, ok := strings.CutPrefix(media, "application/")
	return ok && (subtype == "json" || len(subtype) > len("+json") && strings.HasSuffix(subtype, "+json"))
}

// MaxAge는 Cache-Control 헤더 값들의 max-age다. no-store나 no-cache가 있거나, max-age가 없거나 음이 아닌 정수가 아니면
// 0이다. max-age가 여럿이면 처음 것을 읽는다.
func MaxAge(values []string) time.Duration {
	age := -1
	for _, v := range values {
		for directive := range strings.SplitSeq(v, ",") {
			name, value, _ := strings.Cut(strings.TrimSpace(directive), "=")
			switch strings.ToLower(name) {
			case "no-store", "no-cache":
				return 0
			case "max-age":
				if age < 0 {
					age = parseSeconds(strings.Trim(value, `"`))
				}
			}
		}
	}
	return time.Duration(max(age, 0)) * time.Second
}

// parseSeconds는 10진 정수 v를 maxAgeLimit까지로 읽는다. 정수가 아니면 0이다.
func parseSeconds(v string) int {
	if v == "" || strings.Trim(v, "0123456789") != "" {
		return 0
	}
	n, err := strconv.ParseUint(v, 10, 64)
	if err != nil || n > maxAgeLimit {
		return maxAgeLimit
	}
	return int(n)
}
