package envoyconfig_test

import (
	"encoding/json"
	"flag"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	bootstrapv3 "github.com/envoyproxy/go-control-plane/envoy/config/bootstrap/v3"
	bufferv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/buffer/v3"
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

// variants는 envoy --mode validate로 검사할 설정 조합이다.
var variants = map[string]envoyconfig.Settings{
	"default": {},
	"origin":  {OriginHeader: "x-origin-verify", OriginValue: "variant-origin-value"},
	"cors":    {CORSOrigins: []string{"https://app.example.com", "http://localhost:3100"}},
	"origin-cors": {
		OriginHeader: "x-origin-verify", OriginValue: "variant-origin-value",
		CORSOrigins: []string{"https://app.example.com"},
	},
	"admin-listener":     {AdminListener: true},
	"client-id-metadata": {ClientIDMetadata: true, ClientMetadataProxy: "127.0.0.1:4750"},
	"client-keys-proxy":  {ClientIDMetadata: true, ClientMetadataProxy: "[2001:4860::1]:3128"},
	"resolver": {
		ClientIDMetadata: true, ClientMetadataProxy: "127.0.0.1:4750", Resolver: "https://dns.example.net:8443/dns-query?x=1&y=a%2Fb",
	},
	"new-domain-resolver":  {ClientIDMetadata: true, ClientMetadataProxy: "127.0.0.1:4750", NewDomainResolver: "https://[2001:4860::1]"},
	"rate-limit":           {RateLimit: &envoyconfig.RateLimit{PerAddress: 3, PerIdentifier: 2, Window: 10 * time.Second}},
	"trusted-proxy-hops-1": {TrustedProxyHops: 1},
	"trusted-proxy-hops-2": {TrustedProxyHops: 2},
	"ready-timeout-max":    {ReadyTimeout: 30 * time.Second},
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
		KratosHook:          &envoyconfig.KratosHook{URL: "https://app.example.com/kratos-hooks", Audience: "kratos-hook", ClientID: "kratos-hook"},
		ClientIDMetadata:    true,
		ClientMetadataProxy: "10.0.0.7:3128",
		Resolver:            "https://dns.example.net/dns-query",
		NewDomainResolver:   "https://10.0.0.8/dns-query",
	},
}

func TestVariants(t *testing.T) {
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

func TestPathNormalization(t *testing.T) {
	for name, s := range variants {
		t.Run(name+" 조합에서 공개 리스너만 겹친 슬래시를 합치고 퍼센트 인코딩한 슬래시가 있는 경로를 거절한다", func(t *testing.T) {
			managers := renderedManagers(t, s)
			require.Equal(t, "ingress", managers[0].GetStatPrefix())
			require.True(t, managers[0].GetNormalizePath().GetValue())
			require.True(t, managers[0].GetMergeSlashes())
			require.Equal(t, hcmv3.HttpConnectionManager_REJECT_REQUEST, managers[0].GetPathWithEscapedSlashesAction())
			for _, m := range managers[1:] {
				require.False(t, m.GetMergeSlashes(), "%s 리스너", m.GetStatPrefix())
				require.Zero(t, m.GetPathWithEscapedSlashesAction(), "%s 리스너", m.GetStatPrefix())
			}
		})
	}
}

func TestRequestBodyLimit(t *testing.T) {
	settings := maps.Clone(variants)
	settings["deploy"] = envoyconfig.Settings{RateLimit: &envoyconfig.DefaultRateLimit}
	for name, s := range settings {
		t.Run(name+" 조합에서 클라이언트 정보 리스너와 DNS over HTTPS 리스너를 뺀 모든 리스너는 본문 상한 필터를 하나 두고 어떤 가상 호스트와 경로도 그 필터를 끄지 않는다", func(t *testing.T) {
			managers := slices.DeleteFunc(renderedManagers(t, s), func(m *hcmv3.HttpConnectionManager) bool {
				return m.GetStatPrefix() == "client_metadata" || m.GetStatPrefix() == "doh"
			})
			want := 2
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
