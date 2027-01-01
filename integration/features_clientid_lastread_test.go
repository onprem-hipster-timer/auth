//go:build integration

package integration

import (
	"encoding/json"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func documentLastRead(t *testing.T, id string) time.Time {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), "GET", hydraClients+"/"+url.PathEscape(id), nil)
	require.NoError(t, err)
	resp, err := client.Do(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	require.Equal(t, 200, resp.StatusCode)
	var registered struct {
		Metadata struct {
			LastRead time.Time `json:"document_last_success_at"`
		} `json:"metadata"`
	}
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&registered))
	require.False(t, registered.Metadata.LastRead.IsZero())
	return registered.Metadata.LastRead
}

func TestEnvoyWithFeaturesHydraClientIDMetadataLastRead(t *testing.T) {
	c := newMetadataClient(t, "last-read.example.com", metadataCallback)
	a := newMetadataAuthorization(t, c.id, metadataCallback)
	var first time.Time
	var code string
	t.Run("인가 요청에서 문서를 읽으면 Hydra에 읽은 시각이 남는다", func(t *testing.T) {
		startClientIDPolicy(t, c)
		_, subject := newNamedMember(t, "회원")
		code = codeOf(t, a.location(t, newBrowser(t), subject), metadataCallback)
		first = documentLastRead(t, c.id)
	})
	t.Run("서비스를 다시 띄워 같은 문서로 코드를 교환하면 읽은 시각이 바뀐다", func(t *testing.T) {
		startClientIDPolicy(t, c)
		require.Equal(t, first, documentLastRead(t, c.id))
		require.Equal(t, 200, tokenRequest(t, a.tokenForm(code)).status)
		require.True(t, documentLastRead(t, c.id).After(first))
	})
}
