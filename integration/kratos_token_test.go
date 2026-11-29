//go:build integration

package integration

import (
	"net/http"
	"slices"
	"strings"
	"testing"
)

// API_TOKEN_AUDIENCE를 설정하지 않은 실행(compose.yaml의 test-ory)에서 확인한다.
func TestEnvoyWithKratosAPITokenDisabled(t *testing.T) {
	startKratosPolicy(t)
	session := loginToken(t, newVerifiedMember(t))

	t.Run("tokenize_as=api 요청에 400 tokenize_failed로 응답한다", func(t *testing.T) {
		if resp := tokenize(t, session); resp.status != 400 || resp.body != tokenizeFailedJSON(400) {
			t.Fatalf("토큰 변환 응답: %d %s", resp.status, resp.body)
		}
	})

	t.Run("세션 토큰이 없는 토큰 변환 요청은 401 tokenize_failed로, tokenize_as가 비어 있으면 세션으로 응답한다", func(t *testing.T) {
		missing := tokenize(t, "")
		empty := send(t, "GET", "/identity/sessions/whoami?tokenize_as=", http.Header{"X-Session-Token": {session}}, "")
		if missing.status != 401 || missing.body != tokenizeFailedJSON(401) ||
			empty.status != 200 || !strings.Contains(empty.body, `"identity":`) || strings.Contains(empty.body, `"tokenized"`) {
			t.Fatalf("세션 없는 응답: %d %s, 빈 tokenize_as 응답: %d %s", missing.status, missing.body, empty.status, empty.body)
		}
	})

	t.Run("hydra-keys가 생성한 서명 키는 Hydra의 JWKS에 게시된다", func(t *testing.T) {
		keys := signingKeys(t)
		_, published := discovery(t)
		if len(keys) != 1 || keys[0].Alg != "ES256" || !slices.Contains(kids(published), keys[0].Kid) {
			t.Fatalf("관리 API의 키 %v, 게시된 키 %q", keys, kids(published))
		}
	})
}
