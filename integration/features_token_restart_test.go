//go:build integration

package integration

import (
	"slices"
	"strings"
	"testing"
)

// TestEnvoyWithFeaturesKratosAPIToken이 키를 추가한 뒤 Kratos를 다시 시작하고 실행한다
// (compose.features.yaml의 test-features-ory-restarted). Kratos의 저장소가 메모리이므로 회원을 새로 만든다.
func TestEnvoyWithFeaturesRestartedKratosAPIToken(t *testing.T) {
	startKratosPolicy(t)
	session := loginToken(t, newVerifiedMember(t))

	t.Run("Kratos를 다시 시작하면 마지막에 추가한 키로 서명하고, 이전 키도 게시되어 있다", func(t *testing.T) {
		keys := signingKeys(t)
		_, published := discovery(t)
		kid, _ := mustVerify(t, apiToken(t, session), published)
		if len(keys) != 2 || kid != keys[0].Kid || !strings.HasPrefix(kid, rotatedKeyPrefix) {
			t.Fatalf("서명한 키 %s, 관리 API의 키 %v", kid, keys)
		}
		if !slices.Contains(kids(published), keys[1].Kid) {
			t.Fatalf("이전 키 %s가 게시되지 않음", keys[1].Kid)
		}
	})
}
