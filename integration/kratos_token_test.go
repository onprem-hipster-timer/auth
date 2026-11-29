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

	t.Run("tokenize_as=api 요청에 Kratos의 400 응답 본문을 그대로 반환한다", func(t *testing.T) {
		resp := tokenize(t, session)
		if code, reason := kratosError(resp.body); resp.status != 400 || code != 400 || reason != `Unable to find tokenizer template "api".` {
			t.Fatalf("토큰 변환 응답: %d %s", resp.status, resp.body)
		}
	})

	t.Run("세션 토큰이 없거나 잘못된 토큰 변환 요청에는 Kratos의 401 응답 본문을, tokenize_as가 비어 있으면 세션을 반환한다", func(t *testing.T) {
		empty := send(t, "GET", "/identity/sessions/whoami?tokenize_as=", http.Header{"X-Session-Token": {session}}, "")
		if empty.status != 200 || !strings.Contains(empty.body, `"identity":`) || strings.Contains(empty.body, `"tokenized"`) {
			t.Fatalf("빈 tokenize_as 응답: %d %s", empty.status, empty.body)
		}
		for _, token := range []string{"", "ory_st_invalid"} {
			resp := tokenize(t, token)
			if code, reason := kratosError(resp.body); resp.status != 401 || code != 401 || reason != "No valid session credentials found in the request." {
				t.Fatalf("세션 토큰 %q 응답: %d %s", token, resp.status, resp.body)
			}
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
