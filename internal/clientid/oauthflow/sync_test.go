package oauthflow_test

import (
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/clientid/clientconfig"
	"github.com/onprem-hipster-timer/auth/internal/clientid/clientidtest"
	"github.com/onprem-hipster-timer/auth/internal/clientid/oauthflow"
)

const callback = "https://app.example.com/cb"

func TestAuthorizeCache(t *testing.T) {
	t.Run("max-age 동안은 문서를 다시 가져오지 않고 Hydra도 부르지 않는다", func(t *testing.T) {
		e := newEnv(t, callback)
		for range 3 {
			_, err := e.service.Authorize(t.Context(), authPath(callback))
			require.NoError(t, err)
		}
		assert.Equal(t, 1, e.doc.count())
		assert.Equal(t, []string{"GET " + docURL, "POST " + docURL}, e.hydra.took())
	})
	for _, header := range []string{"", "no-store", "no-cache", "max-age=0", "max-age=1"} {
		t.Run("Cache-Control이 "+strconv.Quote(header)+"인 문서도 1분 동안은 다시 가져오지 않는다", func(t *testing.T) {
			e := newEnv(t, callback)
			e.doc.set(200, document(callback), header)
			_, err := e.service.Authorize(t.Context(), authPath(callback))
			require.NoError(t, err)
			time.Sleep(1100 * time.Millisecond)
			_, err = e.service.Authorize(t.Context(), authPath(callback))
			require.NoError(t, err)
			assert.Equal(t, 1, e.doc.count())
		})
	}
	t.Run("바뀐 문서를 새로 읽으면 Hydra 클라이언트를 바꾼다", func(t *testing.T) {
		e := newEnv(t, callback)
		_, err := e.service.Authorize(t.Context(), authPath(callback))
		require.NoError(t, err)
		e.hydra.took()
		e.doc.set(200, document(callback, "https://app.example.com/new"), "max-age=300")
		_, err = e.service.Authorize(t.Context(), authPath("https://app.example.com/new"))
		require.NoError(t, err)
		assert.Empty(t, e.hydra.took(), "기억한 문서를 쓰는 동안은 바꾸지 않는다")
		admin := httptest.NewServer(e.hydra)
		t.Cleanup(admin.Close)
		restarted := oauthflow.New(clientidtest.Listener(t, e.doc.Server, docHost), admin.URL, clientconfig.Default())
		_, err = restarted.Authorize(t.Context(), authPath("https://app.example.com/new"))
		require.NoError(t, err)
		assert.Equal(t, []string{"GET " + docURL, "PUT " + docURL}, e.hydra.took())
		assert.Equal(t, []any{callback, "https://app.example.com/new"}, e.hydra.stored()["redirect_uris"])
	})
	t.Run("Hydra에 같은 클라이언트가 이미 있으면 문서를 읽은 시각만 바꾼다", func(t *testing.T) {
		e := newEnv(t, callback)
		_, err := e.service.Authorize(t.Context(), authPath(callback))
		require.NoError(t, err)
		e.hydra.took()
		admin := httptest.NewServer(e.hydra)
		t.Cleanup(admin.Close)
		restarted := oauthflow.New(clientidtest.Listener(t, e.doc.Server, docHost), admin.URL, clientconfig.Default())
		_, err = restarted.Authorize(t.Context(), authPath(callback))
		require.NoError(t, err)
		assert.Equal(t, []string{"GET " + docURL, "PATCH " + docURL}, e.hydra.took())
	})
}

func TestAuthorizeScope(t *testing.T) {
	t.Run("설정한 scope가 바뀌면 Hydra 클라이언트의 scope를 그 scope와 offline_access, offline, openid로 바꾼다", func(t *testing.T) {
		e := newEnv(t, callback)
		_, err := e.service.Authorize(t.Context(), authPath(callback))
		require.NoError(t, err)
		e.hydra.took()
		admin := httptest.NewServer(e.hydra)
		t.Cleanup(admin.Close)
		settings := clientconfig.Settings{ReadScope: "files:read", WriteScope: "files:write"}
		restarted := oauthflow.New(clientidtest.Listener(t, e.doc.Server, docHost), admin.URL, settings)
		_, err = restarted.Authorize(t.Context(), authPath(callback))
		require.NoError(t, err)
		assert.Equal(t, []string{"GET " + docURL, "PUT " + docURL}, e.hydra.took())
		assert.Equal(t, "files:read files:write offline_access offline openid", e.hydra.stored()["scope"])
	})
	t.Run("처음 만드는 Hydra 클라이언트의 audience는 설정한 resource가 없으면 비어 있다", func(t *testing.T) {
		e := newEnv(t, callback)
		_, err := e.service.Authorize(t.Context(), authPath(callback))
		require.NoError(t, err)
		assert.Empty(t, e.hydra.stored()["audience"])
	})
	t.Run("설정한 resource가 바뀌면 Hydra 클라이언트의 audience를 그 값으로 바꾼다", func(t *testing.T) {
		e := newEnv(t, callback)
		_, err := e.service.Authorize(t.Context(), authPath(callback))
		require.NoError(t, err)
		e.hydra.took()
		admin := httptest.NewServer(e.hydra)
		t.Cleanup(admin.Close)
		settings := clientconfig.Default()
		settings.Resources = []string{"https://mcp.example.com/mcp", "https://mcp.example.net"}
		restarted := oauthflow.New(clientidtest.Listener(t, e.doc.Server, docHost), admin.URL, settings)
		_, err = restarted.Authorize(t.Context(), authPath(callback))
		require.NoError(t, err)
		assert.Equal(t, []string{"GET " + docURL, "PUT " + docURL}, e.hydra.took())
		assert.Equal(t, []any{"https://mcp.example.com/mcp", "https://mcp.example.net"}, e.hydra.stored()["audience"])
		again := oauthflow.New(clientidtest.Listener(t, e.doc.Server, docHost), admin.URL, settings)
		_, err = again.Authorize(t.Context(), authPath(callback))
		require.NoError(t, err)
		assert.Equal(t, []string{"GET " + docURL, "PATCH " + docURL}, e.hydra.took(), "같은 audience면 시각만 바꾼다")
	})
}

func TestAuthorizeFailures(t *testing.T) {
	for name, tc := range map[string]struct {
		status    int
		body      string
		transient bool
	}{
		"문서가 500으로 답하면 다시 시도할 수 있는 실패다":     {500, document(callback), true},
		"문서가 404로 답하면 다시 시도할 수 없는 실패다":      {404, document(callback), false},
		"받지 않는 문서는 다시 시도할 수 없는 실패다":         {200, `{"client_id":"` + docURL + `"}`, false},
		"client_id가 다른 문서는 다시 시도할 수 없는 실패다": {200, `{"client_id":"https://other.example.com/c","redirect_uris":["` + callback + `"]}`, false},
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t, callback)
			e.doc.set(tc.status, tc.body, "max-age=300")
			_, err := e.service.Authorize(t.Context(), authPath(callback))
			requireRefused(t, err, tc.transient)
			assert.Equal(t, []string{"GET " + docURL}, e.hydra.took())
		})
	}
	t.Run("실패한 문서는 기억하지 않고 다음 요청에 다시 가져온다", func(t *testing.T) {
		e := newEnv(t, callback)
		e.doc.set(200, `{"client_id":"`+docURL+`"}`, "max-age=300")
		_, err := e.service.Authorize(t.Context(), authPath(callback))
		requireRefused(t, err, false)
		e.doc.set(200, document(callback), "max-age=300")
		_, err = e.service.Authorize(t.Context(), authPath(callback))
		require.NoError(t, err)
		assert.Equal(t, 2, e.doc.count())
	})
	t.Run("Hydra에 owner가 다른 같은 id의 클라이언트가 있으면 바꾸지 않고 다시 시도할 수 없는 실패다", func(t *testing.T) {
		e := newEnv(t, callback)
		e.hydra.clients[docURL] = map[string]any{"client_id": docURL, "owner": "operator"}
		_, err := e.service.Authorize(t.Context(), authPath(callback))
		requireRefused(t, err, false)
		assert.Equal(t, []string{"GET " + docURL}, e.hydra.took())
		assert.Equal(t, "operator", e.hydra.stored()["owner"])
	})
	t.Run("Hydra가 500으로 답하면 다시 시도할 수 있는 실패이고 문서를 기억하지 않는다", func(t *testing.T) {
		e := newEnv(t, callback)
		e.hydra.failWith = 500
		_, err := e.service.Authorize(t.Context(), authPath(callback))
		requireRefused(t, err, true)
		e.hydra.failWith = 0
		_, err = e.service.Authorize(t.Context(), authPath(callback))
		require.NoError(t, err)
		assert.Equal(t, 2, e.doc.count())
	})
	t.Run("Hydra가 400으로 답하면 다시 시도할 수 없는 실패다", func(t *testing.T) {
		e := newEnv(t, callback)
		e.hydra.failWith = 400
		_, err := e.service.Authorize(t.Context(), authPath(callback))
		requireRefused(t, err, false)
	})
}

func TestAuthorizeRejectedClient(t *testing.T) {
	t.Run("Hydra가 새 클라이언트를 400으로 받지 않으면 다시 시도할 수 없는 실패다", func(t *testing.T) {
		e := newEnv(t, callback)
		e.hydra.rejectWrites = true
		_, err := e.service.Authorize(t.Context(), authPath(callback))
		requireRefused(t, err, false)
		assert.Equal(t, []string{"GET " + docURL, "POST " + docURL}, e.hydra.took())
	})
	t.Run("Hydra가 바뀐 클라이언트를 400으로 받지 않으면 다시 시도할 수 없는 실패이고 Hydra 클라이언트는 그대로다", func(t *testing.T) {
		e := newEnv(t, callback)
		_, err := e.service.Authorize(t.Context(), authPath(callback))
		require.NoError(t, err)
		e.hydra.took()
		e.hydra.rejectWrites = true
		e.doc.set(200, document(callback, "https://app.example.com/new"), "max-age=300")
		_, err = restarted(t, e).Authorize(t.Context(), authPath(callback))
		requireRefused(t, err, false)
		assert.Equal(t, []string{"GET " + docURL, "PUT " + docURL}, e.hydra.took())
		assert.Equal(t, []any{callback}, e.hydra.stored()["redirect_uris"])
	})
}
