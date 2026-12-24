//go:build integration

package integration

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestEnvoyWithFeaturesHydraPKCE(t *testing.T) {
	startKratosPolicy(t)
	waitForHydra(t)
	a := newAuthorization(t, true)
	patchClient(t, a.clientID, `[{"op":"replace","path":"/token_endpoint_auth_method","value":"client_secret_basic"},`+
		`{"op":"add","path":"/client_secret","value":"integration-client-secret"}]`)
	email, _ := newNamedMember(t, "회원")

	t.Run("비밀 값이 있는 클라이언트는 code_challenge 없이 인가를 요청해도 로그인 뒤 redirect_uri로 code를 받는다", func(t *testing.T) {
		query := a.callbackWith(t, "", "", email)
		require.NotEmpty(t, query.Get("code"), "쿼리 %v", query)
	})
}
