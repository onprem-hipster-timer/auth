package clientid_test

import (
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/clientid"
)

// fetchFrom은 handler로 답하는 서버에서 문서를 가져오고, 서버가 받은 요청 수를 함께 돌려준다.
func fetchFrom(t *testing.T, handler http.HandlerFunc) (clientid.Document, int, error) {
	t.Helper()
	s := serve(t, handler)
	doc, err := clientid.New(s.URL).Fetch(t.Context(), docURL)
	requests, _ := s.seen()
	return doc, len(requests), err
}

func TestFetchStatus(t *testing.T) {
	for _, status := range []int{201, 202, 204, 206, 300, 304, 400, 401, 403, 404, 408, 410, 429, 500, 502, 503, 504} {
		transient := status == 408 || status == 429 || status >= 500
		t.Run("서버가 "+strconv.Itoa(status)+"로 답하면 상태 오류이고 408, 429, 5xx만 다시 시도할 수 있다", func(t *testing.T) {
			_, _, err := fetchFrom(t, func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(status)
				_, _ = io.WriteString(w, docBody)
			})
			requireFailure(t, err, clientid.ReasonStatus, transient)
		})
	}
	redirects := map[string]string{
		"같은 호스트의 다른 경로": "/elsewhere.json",
		"다른 호스트":        "https://other.example.com/client.json",
	}
	for name, location := range redirects {
		for _, status := range []int{301, 302, 303, 307, 308} {
			t.Run(name+"로 가는 "+strconv.Itoa(status)+" 리다이렉트는 따라가지 않고 상태 오류다", func(t *testing.T) {
				_, requests, err := fetchFrom(t, func(w http.ResponseWriter, r *http.Request) {
					if r.URL.Path != "/"+docHost+"/oauth/client.json" {
						jsonHandler(docBody)(w, r)
						return
					}
					http.Redirect(w, r, location, status)
				})
				requireFailure(t, err, clientid.ReasonStatus, false)
				assert.Equal(t, 1, requests)
			})
		}
	}
}

func TestFetchContentType(t *testing.T) {
	accepted := []string{
		"application/json", "application/json; charset=utf-8", "Application/JSON", "application/json ; charset=UTF-8",
		"application/client-metadata+json", "application/vnd.example+json; v=1", "application/json;",
	}
	for _, ct := range accepted {
		t.Run("Content-Type이 "+ct+"이면 문서를 받는다", func(t *testing.T) {
			_, _, err := fetchFrom(t, contentTypeHandler(ct))
			assert.NoError(t, err)
		})
	}
	refused := []string{
		"", "text/json", "text/html", "text/plain", "application/jsonx", "application/x-json", "application/+json",
		"application/json+xml", "application/json; charset", "json", "*/*", "application/*",
	}
	for _, ct := range refused {
		t.Run("Content-Type이 "+strconv.Quote(ct)+"이면 Content-Type 오류다", func(t *testing.T) {
			_, _, err := fetchFrom(t, contentTypeHandler(ct))
			requireFailure(t, err, clientid.ReasonContentType, false)
		})
	}
}

func TestFetchContentTypeLines(t *testing.T) {
	lines := map[string][]string{
		"JSON 다음에 HTML": {"application/json", "text/html"},
		"HTML 다음에 JSON": {"text/html", "application/json"},
		"JSON 두 번":      {"application/json", "application/json"},
	}
	for name, values := range lines {
		t.Run("Content-Type 헤더가 "+name+"으로 두 줄이면 Content-Type 오류다", func(t *testing.T) {
			_, _, err := fetchFrom(t, func(w http.ResponseWriter, _ *http.Request) {
				w.Header()["Content-Type"] = values
				_, _ = io.WriteString(w, docBody)
			})
			requireFailure(t, err, clientid.ReasonContentType, false)
		})
	}
}

func contentTypeHandler(ct string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header()["Content-Type"] = []string{ct}
		_, _ = io.WriteString(w, docBody)
	}
}

// objectOfSize는 길이가 n바이트인 JSON 객체다.
func objectOfSize(n int) string {
	return `{"a":"` + strings.Repeat("x", n-len(`{"a":""}`)) + `"}`
}

func TestFetchBody(t *testing.T) {
	t.Run("본문이 5120바이트이면 받는다", func(t *testing.T) {
		doc, _, err := fetchFrom(t, jsonHandler(objectOfSize(clientid.MaxBodyBytes)))
		require.NoError(t, err)
		assert.Len(t, doc.Body, clientid.MaxBodyBytes)
	})
	t.Run("본문이 5121바이트이면 너무 큰 문서다", func(t *testing.T) {
		_, _, err := fetchFrom(t, jsonHandler(objectOfSize(clientid.MaxBodyBytes+1)))
		requireFailure(t, err, clientid.ReasonTooLarge, false)
	})
	t.Run("Content-Length 없이 끝없이 보내는 본문도 너무 큰 문서다", func(t *testing.T) {
		_, _, err := fetchFrom(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			for r.Context().Err() == nil {
				if _, err := io.WriteString(w, strings.Repeat(" ", 1024)); err != nil {
					return
				}
			}
		})
		requireFailure(t, err, clientid.ReasonTooLarge, false)
	})
	t.Run("앞뒤 공백이 있는 JSON 객체는 받는다", func(t *testing.T) {
		_, _, err := fetchFrom(t, jsonHandler(" \n{\"a\":1}\n "))
		assert.NoError(t, err)
	})
	notObjects := map[string]string{
		"빈 본문": "", "배열": `[{"a":1}]`, "문자열": `"a"`, "수": "1", "null": "null", "true": "true",
		"뒤에 값이 더 붙은 객체": `{"a":1} {}`, "닫히지 않은 객체": `{"a":1`, "이름이 겹친 멤버": `{"a":1,"a":2}`,
		"UTF-8이 아닌 문자열": "{\"a\":\"\xff\"}", "UTF-8이 아닌 이름": "{\"\xc3\":1}", "BOM으로 시작하는 객체": "\xef\xbb\xbf{}",
		"작은따옴표 객체": `{'a':1}`, "JSON이 아닌 본문": "<html></html>",
	}
	for name, body := range notObjects {
		t.Run("본문이 "+name+"이면 JSON 객체가 아니다", func(t *testing.T) {
			_, _, err := fetchFrom(t, jsonHandler(body))
			requireFailure(t, err, clientid.ReasonNotObject, false)
		})
	}
}
