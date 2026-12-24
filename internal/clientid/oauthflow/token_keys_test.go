package oauthflow_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestTokenBodyKeysFailure(t *testing.T) {
	for name, body := range map[string]string{"404로 답하면": "", "받지 않는 키 집합으로 답하면": `{"keys":[{"kty":"oct","k":"AA"}]}`} {
		t.Run("jwks_uri가 "+name+" Hydra 클라이언트의 키를 그대로 두고 이어지는 토큰 요청에서 다시 받지 않는다", func(t *testing.T) {
			e := registeredEnv(t)
			before := e.doc.keysCount()
			status := 200
			if body == "" {
				status = 404
			}
			e.doc.setKeys(status, body, "")
			for range 3 {
				assert.Equal(t, refreshBody(), string(e.service.TokenBody(t.Context(), []byte(refreshBody()))))
			}
			requireKeys(t, e, "k1")
			assert.Equal(t, []string{"GET " + docURL}, e.hydra.took())
			assert.Equal(t, before+1, e.doc.keysCount())
		})
	}
}
