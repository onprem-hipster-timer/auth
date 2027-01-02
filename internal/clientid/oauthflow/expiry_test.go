package oauthflow_test

import (
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/clientid/oauthflow"
)

// mismatch는 client_id가 문서 주소와 다른 문서다.
const mismatch = `{"client_id":"https://other.example.com/client.json"}`

// lastReadAt은 Hydra에 적힌 문서를 마지막으로 읽은 시각을 at으로 바꾼다.
func lastReadAt(e *env, at time.Time) {
	e.hydra.stored()["metadata"].(map[string]any)[lastReadKey] = at.UTC().Format(time.RFC3339Nano)
}

func TestEndAccess(t *testing.T) {
	for name, tc := range map[string]struct {
		status int
		body   string
		age    time.Duration
		end    bool
	}{
		"처음 받은 응답이 404여도 문서를 읽은 지 하루가 지났으면 클라이언트를 지운다": {404, "", 25 * time.Hour, true},
		"문서가 404로 답해도 하루가 지나지 않았으면 클라이언트를 남긴다":         {404, "", 23 * time.Hour, false},
		"문서가 다른 client_id를 적으면 바로 클라이언트를 지운다":          {200, mismatch, time.Second, true},
		"문서에 client_id가 없으면 유예 기간 동안 클라이언트를 남긴다":       {200, "{}", time.Hour, false},
		"읽을 수 없는 문서로 바뀌고 하루가 지났으면 클라이언트를 지운다":          {200, "x", 25 * time.Hour, true},
		"문서가 429로 답하면 하루가 지나도 클라이언트를 남긴다":              {429, "", 25 * time.Hour, false},
		"문서가 408로 답하면 하루가 지나도 클라이언트를 남긴다":              {408, "", 25 * time.Hour, false},
		"일주일 안에 문서가 503으로 답하면 클라이언트를 남긴다":              {503, "", 167 * time.Hour, false},
		"일주일이 지난 뒤 문서가 503으로 답하면 클라이언트를 지운다":           {503, "", 169 * time.Hour, true},
		"일주일이 지난 뒤에도 유효한 문서를 받으면 클라이언트를 남긴다":           {200, keyDocument(keysURL), 169 * time.Hour, false},
	} {
		t.Run(name, func(t *testing.T) {
			e := registeredEnv(t)
			lastReadAt(e, time.Now().Add(-tc.age))
			e.doc.set(tc.status, tc.body, "")
			out, err := e.service.Token(t.Context(), tokenFormType, "", []byte(refreshBody()))
			if tc.end {
				require.Error(t, err)
				require.Equal(t, 400, oauthflow.Status(err))
				require.Nil(t, out)
			} else {
				require.NoError(t, err)
				require.Equal(t, refreshBody(), string(out))
			}
			require.Equal(t, tc.end, e.hydra.stored() == nil)
		})
	}
}

func TestEndAccessRecovery(t *testing.T) {
	t.Run("인가 요청에서 client_id가 다른 문서를 받으면 갱신을 기다리지 않고 클라이언트를 지운다", func(t *testing.T) {
		e := registeredEnv(t)
		e.doc.set(200, mismatch, "")
		_, err := e.service.Authorize(t.Context(), keyPath)
		require.Error(t, err)
		require.Nil(t, e.hydra.stored())
	})
	t.Run("읽은 시각이 없는 클라이언트는 처음 실패한 때부터 세고 서비스를 다시 띄워도 그 시각을 유지한다", func(t *testing.T) {
		e := registeredEnv(t)
		delete(e.hydra.stored()["metadata"].(map[string]any), lastReadKey)
		e.doc.set(404, "", "")
		forwarded(t, e.service, []byte(refreshBody()))
		m := e.hydra.stored()["metadata"].(map[string]any)
		require.Contains(t, m, lastReadKey)
		forwarded(t, restarted(t, e), []byte(refreshBody()))
		require.Equal(t, m, e.hydra.stored()["metadata"])
	})
	t.Run("지우지 못하고 서비스를 다시 띄워 문서가 돌아와도 이전 등록을 지운다", func(t *testing.T) {
		e := registeredEnv(t)
		e.hydra.failDelete = true
		e.doc.set(200, mismatch, "")
		_, err := e.service.Token(t.Context(), tokenFormType, "", []byte(refreshBody()))
		require.Error(t, err)
		require.Equal(t, 503, oauthflow.Status(err))
		require.NotNil(t, e.hydra.stored())
		e.hydra.failDelete = false
		e.doc.set(200, keyDocument(keysURL), "")
		_, tokenErr := restarted(t, e).Token(t.Context(), tokenFormType, "", []byte(refreshBody()))
		require.Error(t, tokenErr)
		require.Equal(t, 400, oauthflow.Status(tokenErr))
		require.Nil(t, e.hydra.stored())
	})
}

func TestEndAccessRecheck(t *testing.T) {
	for name, change := range map[string]func(*testing.T, *env){
		"문서를 기다리는 동안 다른 서비스가 유효한 문서를 읽으면 클라이언트를 지우지 않는다": func(t *testing.T, e *env) {
			other := newKeyEnv(t)
			other.admin = e.admin
			_, err := restarted(t, other).Authorize(t.Context(), keyPath)
			require.NoError(t, err)
		},
		"문서를 기다리는 동안 owner가 바뀌면 클라이언트를 지우지 않는다": func(_ *testing.T, e *env) {
			e.hydra.stored()["owner"] = "operator"
		},
	} {
		t.Run(name, func(t *testing.T) {
			e := registeredEnv(t)
			lastReadAt(e, time.Now().Add(-25*time.Hour))
			e.doc.set(404, "", "")
			e.doc.arrived, e.doc.hold = make(chan struct{}, 1), make(chan struct{})
			release := sync.OnceFunc(func() { close(e.doc.hold) })
			t.Cleanup(release)
			done := make(chan error, 1)
			go func() {
				_, err := e.service.Token(t.Context(), tokenFormType, "", []byte(refreshBody()))
				done <- err
			}()
			<-e.doc.arrived
			change(t, e)
			release()
			require.Error(t, <-done)
			require.NotNil(t, e.hydra.stored())
			require.NotContains(t, e.hydra.took(), "DELETE "+docURL)
		})
	}
	t.Run("읽은 시각이 없던 클라이언트에 다른 서비스가 새로 읽은 시각을 적으면 그 시각을 그대로 둔다", func(t *testing.T) {
		e := registeredEnv(t)
		delete(e.hydra.stored()["metadata"].(map[string]any), lastReadKey)
		e.doc.set(404, "", "")
		e.doc.arrived, e.doc.hold = make(chan struct{}, 1), make(chan struct{})
		done := make(chan error, 1)
		go func() {
			_, err := e.service.Token(t.Context(), tokenFormType, "", []byte(refreshBody()))
			done <- err
		}()
		<-e.doc.arrived
		future := time.Now().Add(time.Hour)
		lastReadAt(e, future)
		close(e.doc.hold)
		require.NoError(t, <-done)
		require.Equal(t, future.UTC().Format(time.RFC3339Nano), e.hydra.stored()["metadata"].(map[string]any)[lastReadKey])
	})
}
