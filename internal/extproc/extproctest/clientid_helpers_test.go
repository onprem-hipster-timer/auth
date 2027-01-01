package extproctest

import (
	"context"
	"sync"

	"github.com/onprem-hipster-timer/auth/internal/clientid/tempclaudecoderedirect"
)

// fakeClientIDs는 정해 둔 답을 돌려주고 받은 값을 기록하는 ClientIDs다. 인가 요청은 문서의 redirect URI가 redirectURIs인
// 클라이언트의 것으로 바꾸고, 토큰 요청 본문은 tokenBody가 있으면 그것으로 바꾼다.
type fakeClientIDs struct {
	mu           sync.Mutex
	err          error
	paths, forms []string
	tokens       []string
	redirectURIs []string
	tokenBody    string
}

func (f *fakeClientIDs) Authorize(_ context.Context, path string) (tempclaudecoderedirect.Authorization, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.paths = append(f.paths, path)
	if f.err != nil {
		return tempclaudecoderedirect.Authorization{}, f.err
	}
	return tempclaudecoderedirect.Authorize(path, f.redirectURIs)
}

func (f *fakeClientIDs) AuthorizeForm(path, contentType string, body []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.forms = append(f.forms, path+" "+contentType+" "+string(body))
	return f.err
}

func (f *fakeClientIDs) Token(_ context.Context, contentType, authorization string, body []byte) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.tokens = append(f.tokens, contentType+" "+authorization+" "+string(body))
	if f.tokenBody != "" {
		return []byte(f.tokenBody), f.err
	}
	return body, f.err
}
