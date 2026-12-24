package extproctest

import (
	"context"
	"sync"
)

// fakeClientIDs는 정해 둔 답을 돌려주고 받은 값을 기록하는 ClientIDs다.
type fakeClientIDs struct {
	mu           sync.Mutex
	err          error
	paths, forms []string
	tokens       []string
}

func (f *fakeClientIDs) Authorize(_ context.Context, path string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.paths = append(f.paths, path)
	return f.err
}

func (f *fakeClientIDs) AuthorizeForm(path, contentType string, body []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.forms = append(f.forms, path+" "+contentType+" "+string(body))
	return f.err
}

func (f *fakeClientIDs) Token(_ context.Context, body []byte) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.tokens = append(f.tokens, string(body))
}
