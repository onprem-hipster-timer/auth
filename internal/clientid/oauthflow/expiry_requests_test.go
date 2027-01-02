package oauthflow_test

import (
	"context"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/clientid/oauthflow"
)

func TestEndAccessAdminFailure(t *testing.T) {
	for name, age := range map[string]time.Duration{
		"유예 기간 안에도":     time.Hour,
		"유예 기간이 지난 뒤에도": 25 * time.Hour,
	} {
		t.Run(name+" 같은 문서를 읽은 시각을 적지 못하면 클라이언트를 남기고 503으로 답한다", func(t *testing.T) {
			e := registeredEnv(t)
			lastReadAt(e, time.Now().Add(-age))
			e.hydra.rejectWrites = true
			_, err := e.service.Token(t.Context(), tokenFormType, "", []byte(refreshBody()))
			require.Equal(t, []string{"GET " + docURL, "GET " + docURL, "PATCH " + docURL}, e.hydra.took())
			require.Error(t, err)
			require.Equal(t, 503, oauthflow.Status(err))
		})
	}
	t.Run("거절된 문서의 유예 기간을 기록하지 못하면 이어지는 토큰 요청에도 503으로 답한다", func(t *testing.T) {
		e := registeredEnv(t)
		delete(e.hydra.stored()["metadata"].(map[string]any), lastReadKey)
		e.doc.set(200, keyDocument(keysURL+"2"), "")
		e.hydra.rejectWrites = true
		for range 2 {
			_, err := e.service.Token(t.Context(), tokenFormType, "", []byte(refreshBody()))
			require.Error(t, err)
			require.Equal(t, 503, oauthflow.Status(err))
		}
	})
	t.Run("지우는 동안 다른 서비스가 문서를 새로 읽으면 지우지 못해도 새 등록에 삭제 표시를 적지 않는다", func(t *testing.T) {
		e := registeredEnv(t)
		e.doc.set(200, mismatch, "")
		updated := time.Now().UTC().Add(time.Minute)
		admin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodDelete {
				lastReadAt(e, updated)
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			e.hydra.ServeHTTP(w, r)
		}))
		t.Cleanup(admin.Close)
		e.admin = admin.URL
		_, err := restarted(t, e).Token(t.Context(), tokenFormType, "", []byte(refreshBody()))
		require.Error(t, err)
		require.Equal(t, 503, oauthflow.Status(err))
		m := e.hydra.stored()["metadata"].(map[string]any)
		require.Equal(t, updated.Format(time.RFC3339Nano), m[lastReadKey])
		require.NotContains(t, m, "document_revocation_pending")
	})
}

func TestEndAccessRetry(t *testing.T) {
	refused := func(t *testing.T, e *env, status int) {
		t.Helper()
		_, err := e.service.Token(t.Context(), tokenFormType, "", []byte(refreshBody()))
		require.Error(t, err)
		require.Equal(t, status, oauthflow.Status(err))
	}
	t.Run("지우지 못하는 동안은 503으로 거절하고 지울 수 있게 되면 다음 토큰 요청에서 지운다", func(t *testing.T) {
		e := registeredEnv(t)
		e.hydra.failDelete = true
		e.doc.set(200, mismatch, "")
		refused(t, e, 503)
		refused(t, e, 503)
		require.NotNil(t, e.hydra.stored())
		e.hydra.failDelete = false
		refused(t, e, 400)
		require.Nil(t, e.hydra.stored())
	})
	t.Run("지우지 못한 클라이언트는 문서가 돌아온 뒤의 인가 요청에서 지우고 새로 만든다", func(t *testing.T) {
		e := registeredEnv(t)
		e.hydra.failDelete = true
		e.doc.set(200, mismatch, "")
		refused(t, e, 503)
		e.hydra.failDelete = false
		e.doc.set(200, keyDocument(keysURL), "")
		e.hydra.took()
		_, err := restarted(t, e).Authorize(t.Context(), keyPath)
		require.NoError(t, err)
		require.Equal(t, []string{"GET " + docURL, "GET " + docURL, "DELETE " + docURL, "POST " + docURL}, e.hydra.took())
		require.NotContains(t, e.hydra.stored()["metadata"], "document_revocation_pending")
	})
	t.Run("지운 뒤 이전과 같은 문서가 돌아오면 다음 인가 요청에서 클라이언트를 다시 만들고 토큰 요청을 넘긴다", func(t *testing.T) {
		e := registeredEnv(t)
		e.doc.set(200, mismatch, "")
		refused(t, e, 400)
		e.doc.set(200, keyDocument(keysURL), "")
		e.hydra.took()
		_, err := e.service.Authorize(t.Context(), keyPath)
		require.NoError(t, err)
		require.Equal(t, []string{"GET " + docURL, "POST " + docURL}, e.hydra.took())
		forwarded(t, e.service, []byte(refreshBody()))
	})
}

func TestEndAccessRequests(t *testing.T) {
	t.Run("Hydra가 받지 않는 값으로 바뀐 문서는 하루 동안 이전 등록으로 넘기고 그 뒤에는 클라이언트를 지운다", func(t *testing.T) {
		e := registeredEnv(t)
		e.hydra.rejectWrites = true
		e.doc.set(200, keyDocument(keysURL+"2"), "")
		forwarded(t, e.service, []byte(refreshBody()))
		require.Equal(t, hydraKeysURL, e.hydra.stored()["jwks_uri"])
		lastReadAt(e, time.Now().Add(-25*time.Hour))
		_, err := restarted(t, e).Token(t.Context(), tokenFormType, "", []byte(refreshBody()))
		require.Error(t, err)
		require.Equal(t, 400, oauthflow.Status(err))
		require.Nil(t, e.hydra.stored())
	})
	t.Run("client_id를 Basic 인증으로 보낸 갱신 요청도 문서를 확인한다", func(t *testing.T) {
		e := registeredEnv(t)
		e.doc.set(200, mismatch, "")
		basic := "Basic " + base64.StdEncoding.EncodeToString([]byte(url.QueryEscape(docURL)+":"))
		_, err := e.service.Token(t.Context(), tokenFormType, basic, []byte("grant_type=refresh_token&refresh_token=r"))
		require.Error(t, err)
		require.Nil(t, e.hydra.stored())
	})
	t.Run("문서가 404로 답하는 유예 기간에도 localhost 주소를 인가 요청과 같은 표기로 바꾼다", func(t *testing.T) {
		e := newEnv(t, "http://localhost/callback")
		_, err := e.service.Authorize(t.Context(), authPath("http://localhost:49152/callback"))
		require.NoError(t, err)
		lastReadAt(e, time.Now().Add(-23*time.Hour))
		e.doc.set(404, "", "")
		body := func(uri string) string { return url.Values{"client_id": {docURL}, "redirect_uri": {uri}}.Encode() }
		got := forwarded(t, restarted(t, e), []byte(body("http://localhost:49152/callback")))
		require.Equal(t, body("http://127.0.0.1:49152/callback"), string(got))
	})
	t.Run("일주일이 지난 뒤 문서가 503으로 답한 인가 요청은 클라이언트를 지우고 503으로 거절한다", func(t *testing.T) {
		e := registeredEnv(t)
		lastReadAt(e, time.Now().Add(-169*time.Hour))
		e.doc.set(503, "", "")
		_, err := e.service.Authorize(t.Context(), keyPath)
		requireRefused(t, err, true)
		require.Nil(t, e.hydra.stored())
	})
	t.Run("읽은 시각이 없는 클라이언트의 토큰 요청은 문서를 기다리다 시간이 끝나도 넘긴다", func(t *testing.T) {
		e := registeredEnv(t)
		delete(e.hydra.stored()["metadata"].(map[string]any), lastReadKey)
		e.doc.arrived, e.doc.hold = make(chan struct{}, 1), make(chan struct{})
		t.Cleanup(func() { close(e.doc.hold) })
		ctx, cancel := context.WithCancel(t.Context())
		go func() { <-e.doc.arrived; cancel() }()
		_, err := e.service.Token(ctx, tokenFormType, "", []byte(refreshBody()))
		require.NoError(t, err)
	})
}
