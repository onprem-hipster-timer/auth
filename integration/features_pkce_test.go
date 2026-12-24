//go:build integration

package integration

import (
	"testing"
)

func TestEnvoyWithFeaturesHydraPKCE(t *testing.T) {
	startKratosPolicy(t)
	waitForHydra(t)
	a := newAuthorization(t, true)
	patchClient(t, a.clientID, `[{"op":"replace","path":"/token_endpoint_auth_method","value":"client_secret_basic"},`+
		`{"op":"add","path":"/client_secret","value":"integration-client-secret"}]`)
	email, _ := newNamedMember(t, "회원")

	t.Run("비밀 값이 있는 클라이언트가 code_challenge 없이 인가를 요청하면 로그인 뒤 redirect_uri로 code 대신 invalid_request를 받는다", func(t *testing.T) {
		assertAuthorizeRefused(t, a.callbackWith(t, "", "", email))
	})
}
