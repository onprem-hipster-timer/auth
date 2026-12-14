package consent_test

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDecideMetadataClientClaims(t *testing.T) {
	t.Run("https client_id 클라이언트의 인가를 수락하면 액세스 토큰과 ID 토큰에 schema_id만 담는다", func(t *testing.T) {
		_, puts := metadataDecide(t, secondFactorSession("identity-1", "totp"))
		require.Len(t, puts, 1)
		require.Equal(t, map[string]any{"access_token": map[string]any{"schema_id": "default"},
			"id_token": map[string]any{"schema_id": "default"}}, puts[0].body["session"])
	})
	t.Run("https client_id 클라이언트가 아니면 이메일 주소와 이름도 담는다", func(t *testing.T) {
		f := &fakeOry{requests: map[string]string{"c1": consentRequestJSON(false, false)},
			sessions: map[string]string{"ory_kratos_session=me": "identity-1"}}
		requestPost(t, newTestService(t, f, ""), `{"consent_challenge":"c1","accept":true}`)
		assertAccepted(t, f.taken())
	})
}
