package clientid

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/clientid/internal/cache"
)

// requireLimited는 err가 reason과 transient의 *Error이고 바탕 오류가 want인지 확인한다.
func requireLimited(t *testing.T, err error, transient bool, want error) {
	t.Helper()
	var failure *Error
	require.ErrorAs(t, err, &failure)
	assert.Equal(t, ReasonUnreachable, failure.Reason)
	assert.Equal(t, transient, failure.Transient)
	assert.ErrorIs(t, err, want)
}

func TestFetchLimit(t *testing.T) {
	t.Run("모두 합친 상한에 닿으면 이름 풀이와 연결 없이 다시 시도할 수 있는 연결 오류다", func(t *testing.T) {
		f := offline(t)
		f.limit = cache.NewLimit(0, 1, 10, time.Now)
		_, err := f.Fetch(t.Context(), "https://client.example.com/oauth/client.json")
		requireLimited(t, err, true, cache.ErrLimit)
	})
	t.Run("도메인의 상한에 닿으면 이름 풀이와 연결 없이 다시 시도할 수 있는 연결 오류이고 모두 합친 수를 쓰지 않는다", func(t *testing.T) {
		f := offline(t)
		f.limit = cache.NewLimit(2, 1, 10, time.Now)
		require.NoError(t, f.limit.Take("https://a.example.com/c", true))
		_, err := f.Fetch(t.Context(), "https://b.example.com/c")
		requireLimited(t, err, true, cache.ErrLimit)
		require.NoError(t, f.limit.Take("https://client.example.org/c", true))
		assert.ErrorIs(t, f.limit.Take("https://client.example.net/c", true), cache.ErrLimit)
	})
	t.Run("주소 모양이 맞지 않는 client_id는 도메인과 모두 합친 수를 쓰지 않는다", func(t *testing.T) {
		f := offline(t)
		f.limit = cache.NewLimit(1, 1, 10, time.Now)
		_, err := f.Fetch(t.Context(), "http://client.example.com/oauth/client.json")
		require.Error(t, err)
		assert.NoError(t, f.limit.Take("https://client.example.com/c", true))
	})
	for _, clientID := range []string{"https://co.uk/oauth/client.json", "https://github.io/oauth/client.json"} {
		t.Run("호스트가 공개 접미사인 "+clientID+"는 이름 풀이와 연결 없이 다시 시도할 수 없는 연결 오류이고 수를 쓰지 않는다", func(t *testing.T) {
			f := offline(t)
			f.limit = cache.NewLimit(1, 1, 10, time.Now)
			_, err := f.Fetch(t.Context(), clientID)
			requireLimited(t, err, false, cache.ErrNoDomain)
			assert.NoError(t, f.limit.Take("https://client.example.com/c", true))
		})
	}
}

func TestFetchLimitRealDocuments(t *testing.T) {
	t.Run("testdata의 실제 문서 주소는 모두 등록 가능 도메인이 있고 연달아 와도 상한에 닿지 않는다", func(t *testing.T) {
		f := New(Options{})
		files, err := filepath.Glob(filepath.Join("testdata", "*.json"))
		require.NoError(t, err)
		require.NotEmpty(t, files)
		for _, file := range files {
			body, err := os.ReadFile(file)
			require.NoError(t, err)
			var doc struct {
				ClientID string `json:"client_id"`
			}
			require.NoError(t, json.Unmarshal(body, &doc))
			assert.NoError(t, f.limit.Take(doc.ClientID, true), file)
		}
	})
}
