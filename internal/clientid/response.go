package clientid

import (
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/onprem-hipster-timer/auth/internal/clientid/internal/respheader"
)

// readResponse는 resp가 200이고, Content-Type이 하나이며 application/json 또는 application/*+json이며, 본문이 maxBytes까지의
// UTF-8 JSON 객체이면 그 본문과 Cache-Control의 유효 시간이다. 이름이 겹친 멤버가 있는 객체는 JSON 객체로 보지 않는다.
func readResponse(resp *http.Response, maxBytes int64) (Document, error) {
	if resp.StatusCode != http.StatusOK {
		return Document{}, fail(ReasonStatus, resp.StatusCode >= 500, fmt.Errorf("상태 %d", resp.StatusCode))
	}
	if types := resp.Header.Values("Content-Type"); len(types) != 1 || !respheader.IsJSON(types[0]) {
		return Document{}, fail(ReasonContentType, false, fmt.Errorf("Content-Type %q", types))
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return Document{}, fail(ReasonUnreachable, true, err)
	}
	if int64(len(body)) > maxBytes {
		return Document{}, fail(ReasonTooLarge, false, fmt.Errorf("본문이 %d바이트를 넘음", maxBytes))
	}
	if value := jsontext.Value(body); !value.IsValid() || value.Kind() != '{' {
		return Document{}, fail(ReasonNotObject, false, errors.New("본문이 UTF-8 JSON 객체가 아님"))
	}
	return Document{Body: body, MaxAge: respheader.MaxAge(resp.Header.Values("Cache-Control"))}, nil
}
