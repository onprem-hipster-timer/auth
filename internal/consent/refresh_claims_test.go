package consent_test

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRefreshMetadataClientClaims(t *testing.T) {
	refresh := func(t *testing.T, issued string) string {
		t.Helper()
		kratos := &fakeKratos{identities: map[string]string{"identity-1": identityJSON}}
		server := httptest.NewServer(kratos)
		t.Cleanup(server.Close)
		body := strings.Replace(hookBody("identity-1"),
			`"extra":{"schema_id":"default","email":"me@example.com","email_verified":false,"name":"옛 이름"}`, `"extra":`+issued, 1)
		resp := request(t, "POST", newRefreshService(t, server.URL), hydraHeader, body)
		require.Equal(t, 200, resp.status, "응답 %+v", resp)
		return resp.body
	}
	t.Run("인가 때 schema_id만 담은 토큰의 갱신은 schema_id만 담는다", func(t *testing.T) {
		require.Equal(t, sessionJSON(`{"schema_id":"default"}`), refresh(t, `{"schema_id":"default"}`))
	})
	t.Run("인가 때 email_verified를 담은 토큰의 갱신은 현재 클레임을 모두 담는다", func(t *testing.T) {
		require.Equal(t, sessionJSON(`{"email":"me@example.com","email_verified":true,"name":"나","schema_id":"default"}`),
			refresh(t, `{"schema_id":"default","email_verified":false,"name":"옛 이름"}`))
	})
	t.Run("인가 때의 클레임이 없는 갱신은 현재 클레임을 모두 담는다", func(t *testing.T) {
		require.Equal(t, sessionJSON(`{"email":"me@example.com","email_verified":true,"name":"나","schema_id":"default"}`),
			refresh(t, `null`))
	})
}
