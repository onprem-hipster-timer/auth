package extproctest

import (
	"context"
	"sync"

	"github.com/onprem-hipster-timer/auth/internal/clientid/oauthflow"
)

// fakeClientIDs는 정해 둔 답을 돌려주고 받은 값을 기록하는 ClientIDs다.
type fakeClientIDs struct {
	mu            sync.Mutex
	authorization oauthflow.Authorization
	err           error
	paths, forms  []string
	tokenBody     string
}

func (f *fakeClientIDs) Authorize(_ context.Context, path string) (oauthflow.Authorization, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.paths = append(f.paths, path)
	return f.authorization, f.err
}

func (f *fakeClientIDs) AuthorizeForm(path, contentType string, body []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.forms = append(f.forms, path+" "+contentType+" "+string(body))
	return f.err
}

func (f *fakeClientIDs) TokenBody(_ context.Context, body []byte) []byte {
	if f.tokenBody != "" {
		return []byte(f.tokenBody)
	}
	return body
}
