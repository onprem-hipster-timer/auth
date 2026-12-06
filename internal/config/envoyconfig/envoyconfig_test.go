package envoyconfig_test

import (
	"encoding/json"
	"flag"
	"maps"
	"os"
	"path/filepath"
	"testing"
	"time"

	bootstrapv3 "github.com/envoyproxy/go-control-plane/envoy/config/bootstrap/v3"
	celv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/access_loggers/filters/cel/v3"
	bufferv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/buffer/v3"
	localratelimitv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/local_ratelimit/v3"
	hcmv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/network/http_connection_manager/v3"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/types/known/anypb"

	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig"
	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

func TestRenderMatchesDeploy(t *testing.T) {
	t.Run("생성한 설정이 저장소의 deploy/envoy.json과 같다", func(t *testing.T) {
		want, err := os.ReadFile("../../../deploy/envoy.json")
		require.NoError(t, err)
		got, err := envoyconfig.Render(envoyconfig.Settings{RateLimit: &envoyconfig.DefaultRateLimit})
		require.NoError(t, err)
		require.Equal(t, want, got, "deploy/envoy.json이 생성 결과와 다르다. go run ./cmd/envoyconfig deploy/envoy.json으로 다시 만든다")
	})
}

// variantsDir가 비어 있지 않으면 TestVariants가 variants의 설정을 <이름>.json으로 쓴다. 통합 테스트의 envoy-variants가
// 이 파일을 Envoy 이미지로 검사한다(integration/compose.yaml).
var variantsDir = flag.String("variants", "", "환경 변수 조합별 설정을 쓸 디렉터리")

// hookSecretFile이 비어 있지 않으면 TestVariants가 훅 리스너를 둔 조합이 읽는 훅 클라이언트 비밀 값 파일을 예시 값으로 쓴다.
// envoy --mode validate는 이 파일이 있어야 통과한다.
var hookSecretFile = flag.String("hook-secret", "", "훅 클라이언트 비밀 값 파일을 쓸 경로")

// variants는 envoy --mode validate로 검사할 설정 조합이다.
var variants = map[string]envoyconfig.Settings{
	"default": {},
	"origin":  {OriginHeader: "x-origin-verify", OriginValue: "variant-origin-value"},
	"cors":    {CORSOrigins: []string{"https://app.example.com", "http://localhost:3100"}},
	"origin-cors": {
		OriginHeader: "x-origin-verify", OriginValue: "variant-origin-value",
		CORSOrigins: []string{"https://app.example.com"},
	},
	"admin-listener":       {AdminListener: true},
	"client-id-metadata":   {ClientIDMetadata: true},
	"rate-limit":           {RateLimit: &envoyconfig.RateLimit{PerAddress: 3, PerIdentifier: 2, Window: 10 * time.Second}},
	"trusted-proxy-hops-1": {TrustedProxyHops: 1},
	"trusted-proxy-hops-2": {TrustedProxyHops: 2},
	"admin-jwt-http": {AdminJWT: &envoyconfig.AdminJWT{
		Issuer: "https://issuer.example.com", JWKSURI: "http://127.0.0.1:9100/jwks.json", Audience: "auth-admin", Subjects: []string{"a", "b"},
	}},
	"admin-jwt-https": {AdminJWT: &envoyconfig.AdminJWT{
		Issuer: "https://issuer.example.com", JWKSURI: "https://issuer.example.com/.well-known/jwks.json", Audience: "auth-admin",
		Subjects: []string{"app-server"},
	}},
	"kratos-hook-http": {KratosHook: &envoyconfig.KratosHook{
		URL: "http://127.0.0.1:9200/hooks", Audience: "kratos-hook", ClientID: "kratos-hook",
	}},
	"kratos-hook-https": {KratosHook: &envoyconfig.KratosHook{
		URL: "https://app.example.com:8443", Audience: "app-kratos-hook", ClientID: "app.hook_1",
	}},
	"all": {
		OriginHeader: "x-origin-verify", OriginValue: "variant-origin-value",
		CORSOrigins:      []string{"https://app.example.com"},
		TrustedProxyHops: 1,
		RateLimit:        &envoyconfig.DefaultRateLimit,
		AdminListener:    true,
		AdminJWT: &envoyconfig.AdminJWT{
			Issuer: "https://issuer.example.com", JWKSURI: "https://issuer.example.com:8443/jwks", Audience: "auth-admin", Subjects: []string{"a"},
		},
		KratosHook:       &envoyconfig.KratosHook{URL: "https://app.example.com/kratos-hooks", Audience: "kratos-hook", ClientID: "kratos-hook"},
		ClientIDMetadata: true,
	},
}

func TestVariants(t *testing.T) {
	if *hookSecretFile != "" {
		files, err := envoyconfig.HookClientFiles(&envoyconfig.KratosHook{Audience: "kratos-hook", ClientID: "kratos-hook"}, nil)
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(*hookSecretFile, files[layout.HookClientSecretFile], 0o644))
	}
	for name, s := range variants {
		t.Run(name+" 조합의 설정은 JSON 객체로 생성된다", func(t *testing.T) {
			out, err := envoyconfig.Render(s)
			require.NoError(t, err)
			var parsed map[string]any
			require.NoError(t, json.Unmarshal(out, &parsed))
			if *variantsDir != "" {
				require.NoError(t, os.WriteFile(filepath.Join(*variantsDir, name+".json"), out, 0o644))
			}
		})
	}
}

// renderedManagers는 s로 생성한 설정에 있는 모든 리스너의 HTTP 연결 관리자다.
func renderedManagers(t *testing.T, s envoyconfig.Settings) []*hcmv3.HttpConnectionManager {
	t.Helper()
	out, err := envoyconfig.Render(s)
	require.NoError(t, err)
	var b bootstrapv3.Bootstrap
	require.NoError(t, protojson.Unmarshal(out, &b))
	var managers []*hcmv3.HttpConnectionManager
	for _, l := range b.GetStaticResources().GetListeners() {
		for _, chain := range l.GetFilterChains() {
			for _, f := range chain.GetFilters() {
				var m hcmv3.HttpConnectionManager
				if f.GetTypedConfig().MessageIs(&m) {
					require.NoError(t, f.GetTypedConfig().UnmarshalTo(&m))
					managers = append(managers, &m)
				}
			}
		}
	}
	require.NotEmpty(t, managers)
	return managers
}

func TestRateLimitedReplyRetryAfter(t *testing.T) {
	settings := maps.Clone(variants)
	settings["deploy"] = envoyconfig.Settings{RateLimit: &envoyconfig.DefaultRateLimit}
	for name, s := range settings {
		t.Run(name+" 조합의 local_ratelimit 필터는 모두 Retry-After를 붙이고, 제한 응답 본문은 그 필터가 거절한 응답에만 쓴다", func(t *testing.T) {
			limits, mappers := 0, 0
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
				for _, mapper := range m.GetLocalReplyConfig().GetMappers() {
					ext := mapper.GetFilter().GetExtensionFilter()
					require.Equal(t, "envoy.access_loggers.extension_filters.cel", ext.GetName())
					var cel celv3.ExpressionFilter
					require.NoError(t, ext.GetTypedConfig().UnmarshalTo(&cel))
					require.Equal(t, "response.code_details == 'local_rate_limited'", cel.GetExpression())
					mappers++
				}
			}
			if s.RateLimit != nil {
				require.Equal(t, 2, limits, "local_ratelimit 필터 수")
				require.Equal(t, 1, mappers, "제한 응답 본문을 바꾸는 설정 수")
			} else {
				require.Zero(t, limits+mappers, "요청 제한을 끈 설정")
			}
		})
	}
}

func TestRequestBodyLimit(t *testing.T) {
	settings := maps.Clone(variants)
	settings["deploy"] = envoyconfig.Settings{RateLimit: &envoyconfig.DefaultRateLimit}
	for name, s := range settings {
		t.Run(name+" 조합의 모든 리스너는 본문 상한 필터를 하나 두고 어떤 가상 호스트와 경로도 그 필터를 끄지 않는다", func(t *testing.T) {
			managers := renderedManagers(t, s)
			want := 1
			if s.AdminListener {
				want++
			}
			if s.KratosHook != nil {
				want++
			}
			require.Len(t, managers, want, "리스너 수")
			for _, m := range managers {
				var limits []uint32
				for _, f := range m.GetHttpFilters() {
					var b bufferv3.Buffer
					if f.GetTypedConfig().MessageIs(&b) {
						require.NoError(t, f.GetTypedConfig().UnmarshalTo(&b))
						limits = append(limits, b.GetMaxRequestBytes().GetValue())
					}
				}
				require.Equal(t, []uint32{layout.MaxRequestBytes}, limits, "%s 리스너의 본문 상한", m.GetStatPrefix())
				for _, host := range m.GetRouteConfig().GetVirtualHosts() {
					requireNoBufferOverride(t, host.GetTypedPerFilterConfig(), "가상 호스트 "+host.GetName())
					for _, r := range host.GetRoutes() {
						requireNoBufferOverride(t, r.GetTypedPerFilterConfig(), "경로 "+r.GetMatch().String())
					}
				}
			}
		})
	}
}

// requireNoBufferOverride는 경로별 필터 설정에 buffer 필터의 설정이 없는지 확인한다.
func requireNoBufferOverride(t *testing.T, perFilter map[string]*anypb.Any, where string) {
	t.Helper()
	for name, config := range perFilter {
		require.False(t, config.MessageIs(&bufferv3.BufferPerRoute{}), "%s의 %s 설정", where, name)
	}
}
