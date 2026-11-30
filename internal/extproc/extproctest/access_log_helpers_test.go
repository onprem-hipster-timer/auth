package extproctest

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"strings"
	"sync"
	"testing"

	extprocconfigv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/ext_proc/v3"
	extprocv3 "github.com/envoyproxy/go-control-plane/envoy/service/ext_proc/v3"
	"github.com/stretchr/testify/require"
)

// syncBuffer는 스트림 처리와 테스트가 함께 읽고 쓰는 버퍼다.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) lines(t *testing.T) []map[string]any {
	t.Helper()
	b.mu.Lock()
	defer b.mu.Unlock()
	var lines []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(b.buf.String()), "\n") {
		if line == "" {
			continue
		}
		var m map[string]any
		require.NoError(t, json.Unmarshal([]byte(line), &m), "기록을 읽을 수 없음: %s", line)
		lines = append(lines, m)
	}
	return lines
}

func responseBody(body string, endOfStream bool) *extprocv3.ProcessingRequest {
	return &extprocv3.ProcessingRequest{Request: &extprocv3.ProcessingRequest_ResponseBody{
		ResponseBody: &extprocv3.HttpBody{Body: []byte(body), EndOfStream: endOfStream},
	}}
}

const (
	loginResponse        = `{"session_token":"ory_st_secret","session":{"id":"s1","identity":{"id":"identity-1","traits":{"email":"me@example.com"}}}}`
	registrationResponse = `{"identity":{"id":"identity-2","traits":{"email":"new@example.com"}},"session_token":"ory_st_secret","session":{"id":"s2","identity":{"id":"identity-2"}}}`
)

// answer는 method path 요청을 넘긴 뒤 Kratos가 status와 body로 답한 것처럼 응답 헤더·본문을 보낸다.
// 본문 단계의 답을 돌려준다(본문을 받지 않는 요청이면 nil).
func answer(t *testing.T, stream extprocv3.ExternalProcessor_ProcessClient, method, path, status, body string) *extprocv3.ProcessingResponse {
	t.Helper()
	var resp *extprocv3.ProcessingResponse
	if method == "GET" {
		resp = exchange(t, stream, fromIP(method, path, formType, "203.0.113.9", true))
	} else {
		resp = submitForm(t, stream, method, path, "203.0.113.9")
	}
	mode := resp.GetModeOverride()
	require.NotNil(t, resp.GetRequestHeaders(), "넘기지 않음: %v", resp)
	if mode.GetResponseHeaderMode() != extprocconfigv3.ProcessingMode_SEND {
		return nil
	}
	exchange(t, stream, responseHeaders(status))
	if mode.GetResponseBodyMode() != extprocconfigv3.ProcessingMode_BUFFERED_PARTIAL {
		return nil
	}
	return exchange(t, stream, responseBody(body, true))
}

// recordKeys는 JSON 객체 한 줄의 최상위 키를 적힌 순서대로 돌려준다.
func recordKeys(t *testing.T, raw string) []string {
	t.Helper()
	var keys []string
	dec := jsontext.NewDecoder(strings.NewReader(raw))
	_, err := dec.ReadToken()
	require.NoError(t, err)
	for dec.PeekKind() != '}' {
		key, err := dec.ReadToken()
		require.NoError(t, err)
		keys = append(keys, key.String())
		require.NoError(t, dec.SkipValue())
	}
	return keys
}
