//go:build integration

package integration

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestEnvoyWithHydraClientIDMetadataOff(t *testing.T) {
	c := newMetadataClient(t, "off.example.com", metadataCallback)
	startHydraPolicy(t)
	waitForEnvoy(t, "/health/ready")

	t.Run("기능을 끄면 client_id가 https 주소인 인가 요청을 Hydra가 모르는 클라이언트로 거절하고 문서를 가져오지 않는다", func(t *testing.T) {
		resp := newBrowser(t).do(t, "GET", newMetadataAuthorization(t, c.id, metadataCallback).url(), nil, "")
		require.Equal(t, 302, resp.status, "응답: %d %s", resp.status, resp.body)
		location := resp.header.Get("Location")
		require.True(t, strings.HasPrefix(location, envoyURL+"/oauth2/fallbacks/error?"), "Location %q", location)
		require.Equal(t, "invalid_client", locationQuery(t, location).Get("error"), "Location %q", location)
		require.Zero(t, c.requests.Load())
	})
	t.Run("기능을 끄면 discovery 문서에 client_id_metadata_document_supported가 없다", func(t *testing.T) {
		resp := send(t, "GET", "/.well-known/oauth-authorization-server", http.Header{}, "")
		require.Equal(t, 200, resp.status, "응답: %s", resp.body)
		var doc map[string]any
		require.NoError(t, json.Unmarshal([]byte(resp.body), &doc))
		require.NotContains(t, doc, "client_id_metadata_document_supported")
	})
}
