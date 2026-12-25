package envoyconfig_test

import (
	"maps"
	"testing"

	celv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/access_loggers/filters/cel/v3"
	localratelimitv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/local_ratelimit/v3"
	hcmv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/network/http_connection_manager/v3"
	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig"
)

func TestRateLimitedReplyRetryAfter(t *testing.T) {
	settings := maps.Clone(variants)
	settings["deploy"] = envoyconfig.Settings{RateLimit: &envoyconfig.DefaultRateLimit}
	for name, s := range settings {
		t.Run(name+" 조합의 local_ratelimit 필터는 모두 Retry-After를 붙인다", func(t *testing.T) {
			limits := 0
			for _, m := range renderedManagers(t, s) {
				for _, f := range m.GetHttpFilters() {
					var c localratelimitv3.LocalRateLimit
					if !f.GetTypedConfig().MessageIs(&c) {
						continue
					}
					require.NoError(t, f.GetTypedConfig().UnmarshalTo(&c))
					require.True(t, c.GetEnableRetryAfterHeader(), "%s 필터의 enable_retry_after_header", f.GetName())
					// 토큰이 0개인 기본 버킷은 Retry-After 없이 거절한다
					if b := c.GetTokenBucket(); b != nil {
						require.NotZero(t, b.GetMaxTokens(), "%s 필터의 기본 버킷", f.GetName())
					}
					limits++
				}
			}
			want := 1
			if s.RateLimit != nil {
				want = 3
			}
			if s.ClientIDMetadata {
				want++
			}
			require.Equal(t, want, limits, "local_ratelimit 필터 수")
		})
	}
}

// localReplies는 m이 본문을 바꾸는 응답의 CEL 식마다 바꿀 본문이다. 모두 application/json인지도 확인한다.
func localReplies(t *testing.T, m *hcmv3.HttpConnectionManager) map[string]string {
	t.Helper()
	replies := map[string]string{}
	for _, mapper := range m.GetLocalReplyConfig().GetMappers() {
		var cel celv3.ExpressionFilter
		require.NoError(t, mapper.GetFilter().GetExtensionFilter().GetTypedConfig().UnmarshalTo(&cel))
		body := mapper.GetBodyFormatOverride()
		require.Equal(t, "application/json", body.GetContentType(), cel.GetExpression())
		require.Nil(t, mapper.GetStatusCode(), "%s의 응답 상태는 바꾸지 않는다", cel.GetExpression())
		replies[cel.GetExpression()] = body.GetTextFormatSource().GetInlineString()
	}
	return replies
}

func TestLocalReplies(t *testing.T) {
	const received = "metadata.filter_metadata['auth.access_log']['path']"
	settings := maps.Clone(variants)
	settings["deploy"] = envoyconfig.Settings{RateLimit: &envoyconfig.DefaultRateLimit}
	for name, s := range settings {
		t.Run(name+" 조합은 공개 리스너의 요청 제한 응답과 상태 확인 응답의 본문만 바꾼다", func(t *testing.T) {
			managers := renderedManagers(t, s)
			replies := localReplies(t, managers[0])
			require.Len(t, replies, 3)
			require.Contains(t, replies["response.code_details == 'local_rate_limited'"], "%RESP(RETRY-AFTER)%")
			require.JSONEq(t, `{"status":"ok"}`, replies[received+" == '/health/alive' && response.code == 200"])
			require.JSONEq(t, `{"status":"unavailable"}`,
				replies[received+" in ['/health/alive', '/health/ready'] && response.code >= 500"])
			for _, m := range managers[1:] {
				require.Empty(t, localReplies(t, m), "%s 리스너", m.GetStatPrefix())
			}
		})
	}
}
