package oauthflow

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/clientid"
	"github.com/onprem-hipster-timer/auth/internal/clientid/clientconfig"
	"github.com/onprem-hipster-timer/auth/internal/clientid/internal/cache"
)

const agingID = "https://client.example.com/oauth/client.json"

// aging은 시각 readAt에 문서를 읽은 agingID 클라이언트 하나가 있는 Service다. 시각 now와 문서 주소가 답할 상태 status를 바꿀 수 있다.
type aging struct {
	*Service
	mu          sync.Mutex
	readAt, now time.Time
	status      int
	// calls는 문서 주소("DOC")와 Hydra 관리 API(메서드)가 받은 요청이다
	calls []string
}

func (a *aging) called(name string) int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(slices.DeleteFunc(slices.Clone(a.calls), func(c string) bool { return c != name }))
}

// refreshAt은 문서를 읽고 age가 지난 때 문서 주소가 status로 답하면 온 토큰 요청의 결과다.
func (a *aging) refreshAt(t *testing.T, age time.Duration, status int) error {
	t.Helper()
	a.mu.Lock()
	a.now, a.status = a.readAt.Add(age), status
	a.mu.Unlock()
	return a.refresh(t.Context(), agingID)
}

func newAging(t *testing.T) *aging {
	t.Helper()
	a := &aging{readAt: time.Unix(1_000_000, 0).UTC()}
	record := func(name string) { a.mu.Lock(); defer a.mu.Unlock(); a.calls = append(a.calls, name) }
	doc := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		record("DOC")
		w.WriteHeader(a.status)
	}))
	t.Cleanup(doc.Close)
	admin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		record(r.Method)
		if r.Method == http.MethodDelete {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"client_id": agingID, "owner": Owner, "metadata": map[string]any{lastReadKey: a.readAt}})
	}))
	t.Cleanup(admin.Close)
	a.Service = New(doc.URL, admin.URL, clientconfig.Default())
	now := func() time.Time { a.mu.Lock(); defer a.mu.Unlock(); return a.now }
	a.Service.now = now
	a.failed = cache.New[fallback](MaxCachedClients, now)
	return a
}

func TestDocumentDeadline(t *testing.T) {
	const day, week = 24 * time.Hour, 7 * 24 * time.Hour
	for name, tc := range map[string]struct {
		status int
		limit  time.Duration
	}{
		"문서가 404로 답하면 정확히 하루":   {404, day},
		"문서가 503으로 답하면 정확히 일주일": {503, week},
	} {
		t.Run(name+"까지는 넘기고 그 직후에는 클라이언트를 지운다", func(t *testing.T) {
			a := newAging(t)
			require.NoError(t, a.refreshAt(t, tc.limit, tc.status))
			require.Zero(t, a.called("DELETE"))
			a = newAging(t)
			require.ErrorIs(t, a.refreshAt(t, tc.limit+time.Nanosecond, tc.status), errEnded)
			require.Equal(t, 1, a.called("DELETE"))
		})
		t.Run(name+"까지 넘긴 뒤 문서를 다시 받지 않는 1분 안에 기한이 지나면 바로 클라이언트를 지운다", func(t *testing.T) {
			a := newAging(t)
			require.NoError(t, a.refreshAt(t, tc.limit-time.Second, tc.status))
			require.NoError(t, a.refreshAt(t, tc.limit, tc.status))
			require.ErrorIs(t, a.refreshAt(t, tc.limit+time.Nanosecond, tc.status), errEnded)
			require.Equal(t, 1, a.called("DOC"))
			require.Equal(t, 1, a.called("DELETE"))
		})
	}
	t.Run("문서가 503, 404, 503, 404로 번갈아 답해도 기한은 마지막으로 읽은 때부터 센다", func(t *testing.T) {
		a := newAging(t)
		require.NoError(t, a.refreshAt(t, time.Hour, 503))
		require.NoError(t, a.refreshAt(t, 23*time.Hour, 404))
		require.NoError(t, a.refreshAt(t, 30*time.Hour, 503))
		require.Zero(t, a.called("DELETE"))
		require.ErrorIs(t, a.refreshAt(t, 31*time.Hour, 404), errEnded)
		require.Equal(t, 4, a.called("DOC"))
		require.Equal(t, 1, a.called("DELETE"))
	})
}

func TestEndForgetsDocument(t *testing.T) {
	t.Run("클라이언트를 지우면 기억한 문서도 버린다", func(t *testing.T) {
		a := newAging(t)
		a.clients.Put(agingID, clientid.Client{ID: agingID}, MaxCacheAge)
		require.ErrorIs(t, a.end(t.Context(), agingID, a.readAt), errEnded)
		_, ok := a.clients.Get(agingID)
		require.False(t, ok)
	})
}
