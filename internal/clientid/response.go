package clientid

import (
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// maxAgeLimit는 max-age 값의 상한이다. 더 큰 값은 이 값으로 읽는다(RFC 9111 1.2.2).
const maxAgeLimit = 1 << 31

// readResponse는 resp가 200이고, Content-Type이 하나이며 application/json 또는 application/*+json이며, 본문이 MaxBodyBytes까지의
// UTF-8 JSON 객체이면 그 본문과 Cache-Control의 유효 시간이다. 이름이 겹친 멤버가 있는 객체는 JSON 객체로 보지 않는다.
func readResponse(resp *http.Response) (Document, error) {
	if resp.StatusCode != http.StatusOK {
		status := resp.StatusCode
		transient := status == http.StatusRequestTimeout || status == http.StatusTooManyRequests || status >= 500
		return Document{}, fail(ReasonStatus, transient, fmt.Errorf("상태 %d", status))
	}
	if types := resp.Header.Values("Content-Type"); len(types) != 1 || !isJSONMediaType(types[0]) {
		return Document{}, fail(ReasonContentType, false, fmt.Errorf("Content-Type %q", types))
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, MaxBodyBytes+1))
	if err != nil {
		return Document{}, fail(ReasonUnreachable, true, err)
	}
	if len(body) > MaxBodyBytes {
		return Document{}, fail(ReasonTooLarge, false, fmt.Errorf("본문이 %d바이트를 넘음", MaxBodyBytes))
	}
	if value := jsontext.Value(body); !value.IsValid() || value.Kind() != '{' {
		return Document{}, fail(ReasonNotObject, false, errors.New("본문이 UTF-8 JSON 객체가 아님"))
	}
	return Document{Body: body, MaxAge: maxAge(resp.Header.Values("Cache-Control"))}, nil
}

// isJSONMediaType은 Content-Type 값 v의 미디어 타입이 application/json이나 application/<이름>+json이면 true다.
func isJSONMediaType(v string) bool {
	media, _, err := mime.ParseMediaType(v)
	if err != nil {
		return false
	}
	subtype, ok := strings.CutPrefix(media, "application/")
	return ok && (subtype == "json" || len(subtype) > len("+json") && strings.HasSuffix(subtype, "+json"))
}

// maxAge는 Cache-Control 헤더 값들의 max-age다. no-store나 no-cache가 있거나, max-age가 없거나 음이 아닌 정수가 아니면
// 0이다. max-age가 여럿이면 처음 것을 읽는다.
func maxAge(values []string) time.Duration {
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
