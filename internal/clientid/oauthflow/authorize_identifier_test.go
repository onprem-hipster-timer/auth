package oauthflow_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/clientid/clientconfig"
)

func TestAuthorizeOwnIdentifier(t *testing.T) {
	for name, edit := range map[string]func(*clientconfig.Settings){
		"issuer와 같은 client_id":   func(s *clientconfig.Settings) { s.Issuer = docURL },
		"resource와 같은 client_id": func(s *clientconfig.Settings) { s.Resources = []string{"https://mcp.example.com/mcp", docURL} },
	} {
		t.Run(name+"의 인가 요청은 문서를 가져오지 않고 Hydra를 부르지 않으며 넘기지 않는다", func(t *testing.T) {
			settings := clientconfig.Default()
			edit(&settings)
			e := newEnvWith(t, nil, settings, "https://app.example.com/cb")
			_, err := e.service.Authorize(t.Context(), authPath("https://app.example.com/cb"))
			requireRefused(t, err, false)
			assert.Zero(t, e.doc.count())
			assert.Empty(t, e.hydra.took())
		})
	}
	t.Run("issuer, resource와 호스트만 같고 경로가 다른 client_id의 인가 요청은 넘긴다", func(t *testing.T) {
		settings := clientconfig.Default()
		settings.Issuer = "https://" + docHost + "/"
		settings.Resources = []string{"https://" + docHost + "/mcp", "https://" + docHost}
		e := newEnvWith(t, nil, settings, "https://app.example.com/cb")
		_, err := e.service.Authorize(t.Context(), authPath("https://app.example.com/cb"))
		require.NoError(t, err)
		assert.Equal(t, 1, e.doc.count())
		assert.Equal(t, []string{"GET " + docURL, "POST " + docURL}, e.hydra.took())
	})
}
