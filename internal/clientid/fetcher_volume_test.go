package clientid_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/clientid"
)

// blockingHandler는 요청이 올 때마다 arrived에 알리고 release가 닫힐 때까지 기다린 뒤 docBody로 답한다.
func blockingHandler(arrived chan<- string, release <-chan struct{}) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		arrived <- r.URL.Path
		select {
		case <-release:
		case <-r.Context().Done():
			return
		}
		jsonHandler(docBody)(w, r)
	}
}

// fetchAll은 clientIDs를 동시에 가져오기 시작하고, 끝나면 결과를 보내는 채널을 돌려준다.
func fetchAll(ctx context.Context, f *clientid.Fetcher, clientIDs ...string) <-chan error {
	results := make(chan error, len(clientIDs))
	for _, id := range clientIDs {
		go func() {
			doc, err := f.Fetch(ctx, id)
			if err == nil && string(doc.Body) != docBody {
				err = assert.AnError
			}
			results <- err
		}()
	}
	return results
}

func TestFetchSharesSameURL(t *testing.T) {
	t.Run("같은 주소를 동시에 가져오면 요청은 한 번이고 모두 같은 문서를 받는다", func(t *testing.T) {
		arrived, release := make(chan string, 10), make(chan struct{})
		s := serve(t, blockingHandler(arrived, release))
		f := clientid.New(options(t, s, nil))
		first := fetchAll(t.Context(), f, docURL)
		<-arrived
		rest := fetchAll(t.Context(), f, docURL, docURL, docURL, docURL, docURL, docURL, docURL, docURL, docURL)
		time.Sleep(200 * time.Millisecond)
		close(release)
		require.NoError(t, <-first)
		for range 9 {
			require.NoError(t, <-rest)
		}
		requests, _ := s.seen()
		assert.Len(t, requests, 1)
	})
	t.Run("함께 기다리던 호출 하나가 그만두어도 다른 호출은 문서를 받는다", func(t *testing.T) {
		arrived, release := make(chan string, 10), make(chan struct{})
		s := serve(t, blockingHandler(arrived, release))
		f := clientid.New(options(t, s, nil))
		ctx, cancel := context.WithCancel(t.Context())
		first := fetchAll(ctx, f, docURL)
		<-arrived
		second := fetchAll(t.Context(), f, docURL)
		cancel()
		requireFailure(t, <-first, clientid.ReasonUnreachable, true)
		close(release)
		require.NoError(t, <-second)
		requests, _ := s.seen()
		assert.Len(t, requests, 1)
	})
	t.Run("다른 주소는 동시에 가져와도 따로 요청한다", func(t *testing.T) {
		arrived, release := make(chan string, 10), make(chan struct{})
		s := serve(t, blockingHandler(arrived, release))
		results := fetchAll(t.Context(), clientid.New(options(t, s, nil)), docURL, docURL+"2")
		<-arrived
		<-arrived
		close(release)
		require.NoError(t, <-results)
		require.NoError(t, <-results)
	})
}

func TestFetchConcurrencyLimit(t *testing.T) {
	t.Run("16개를 가져오는 중이면 17번째는 요청하지 못하고 연결 오류이며, 자리가 나면 다시 가져온다", func(t *testing.T) {
		arrived, release := make(chan string, 32), make(chan struct{})
		var hosts []string
		for i := range clientid.MaxConcurrentFetches + 2 {
			hosts = append(hosts, limitHost(i))
		}
		s, opts := serveDomains(t, blockingHandler(arrived, release), limitDomains, hosts)
		f := clientid.New(opts)
		var ids []string
		for _, host := range hosts[:clientid.MaxConcurrentFetches] {
			ids = append(ids, "https://"+host+"/c")
		}
		running := fetchAll(t.Context(), f, ids...)
		for range clientid.MaxConcurrentFetches {
			<-arrived
		}
		ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
		defer cancel()
		_, err := f.Fetch(ctx, "https://"+hosts[clientid.MaxConcurrentFetches]+"/c")
		requireFailure(t, err, clientid.ReasonUnreachable, true)
		requests, _ := s.seen()
		assert.Len(t, requests, clientid.MaxConcurrentFetches)

		close(release)
		for range clientid.MaxConcurrentFetches {
			require.NoError(t, <-running)
		}
		_, err = f.Fetch(t.Context(), "https://"+hosts[clientid.MaxConcurrentFetches+1]+"/c")
		assert.NoError(t, err)
	})
}
