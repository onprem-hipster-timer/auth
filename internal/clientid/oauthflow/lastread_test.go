package oauthflow_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const lastReadKey = "document_last_success_at"

func TestDocumentLastRead(t *testing.T) {
	t.Run("인가 때 문서를 읽은 시각은 기억한 문서를 쓰는 동안 그대로이고 다른 서비스가 같은 문서를 새로 읽으면 바뀐다", func(t *testing.T) {
		e := newEnv(t, callback)
		read := func() time.Time {
			s, _ := e.hydra.stored()["metadata"].(map[string]any)[lastReadKey].(string)
			at, err := time.Parse(time.RFC3339Nano, s)
			require.NoError(t, err)
			return at
		}
		before := time.Now()
		_, err := e.service.Authorize(t.Context(), authPath(callback))
		require.NoError(t, err)
		first := read()
		require.False(t, first.Before(before))
		e.service.Token(t.Context(), tokenFormType, "", []byte(refreshBody()))
		require.Equal(t, first, read())
		restarted(t, e).Token(t.Context(), tokenFormType, "", []byte(refreshBody()))
		require.True(t, read().After(first))
	})
	t.Run("문서를 받지 못하면 Hydra에 적은 시각을 바꾸지 않는다", func(t *testing.T) {
		e := registeredEnv(t)
		m := e.hydra.stored()["metadata"].(map[string]any)
		require.Contains(t, m, lastReadKey)
		e.doc.set(503, "", "")
		e.service.Token(t.Context(), tokenFormType, "", []byte(refreshBody()))
		require.Equal(t, m, e.hydra.stored()["metadata"])
	})
	t.Run("다른 서비스가 더 나중에 읽은 시각이 있으면 이전 시각과 문서로 덮어쓰지 않는다", func(t *testing.T) {
		e := registeredEnv(t)
		future := time.Now().UTC().Add(time.Hour).Format(time.RFC3339Nano)
		e.hydra.stored()["metadata"].(map[string]any)[lastReadKey] = future
		e.doc.set(200, keyDocument(keysURL+"2"), "")
		e.service.Token(t.Context(), tokenFormType, "", []byte(refreshBody()))
		require.Equal(t, future, e.hydra.stored()["metadata"].(map[string]any)[lastReadKey])
		require.Equal(t, hydraKeysURL, e.hydra.stored()["jwks_uri"])
	})
}
