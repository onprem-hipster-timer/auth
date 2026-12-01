package envoyconfig

import (
	"testing"

	accesslogv3 "github.com/envoyproxy/go-control-plane/envoy/config/accesslog/v3"
	streamv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/access_loggers/stream/v3"
	extprocv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/ext_proc/v3"
	headertometadatav3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/header_to_metadata/v3"
	hcmv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/network/http_connection_manager/v3"
	"github.com/stretchr/testify/require"
)

func adminManager(t *testing.T) *hcmv3.HttpConnectionManager {
	t.Helper()
	var manager hcmv3.HttpConnectionManager
	require.NoError(t, adminListener().GetFilterChains()[0].GetFilters()[0].GetTypedConfig().UnmarshalTo(&manager))
	return &manager
}

func requireAccessLog(t *testing.T, logs []*accesslogv3.AccessLog, listener string) {
	t.Helper()
	require.Len(t, logs, 1)
	require.NotNil(t, logs[0].GetFilter().GetNotHealthCheckFilter(), "상태 확인 요청은 남기지 않는다")
	var stdout streamv3.StdoutAccessLog
	require.NoError(t, logs[0].GetTypedConfig().UnmarshalTo(&stdout))
	fields := stdout.GetLogFormat().GetJsonFormat().GetFields()
	require.Len(t, fields, len(AccessLogFields)+1)
	require.Equal(t, listener, fields["listener"].GetStringValue())
	for _, f := range AccessLogFields {
		require.Equal(t, f.Format, fields[f.Name].GetStringValue(), f.Name)
		require.NotContains(t, f.Format, "%PATH", "%s는 경로를 바꾼 뒤의 :path나 쿼리 문자열을 남기지 않는다", f.Name)
		require.NotContains(t, f.Format, ":PATH", f.Name)
	}
}

func TestAccessLog(t *testing.T) {
	t.Run("공개 리스너와 관리 리스너는 같은 필드의 JSON 접근 로그를 리스너 이름과 함께 표준 출력에 남긴다", func(t *testing.T) {
		requireAccessLog(t, publicManager(t, Settings{RateLimit: &DefaultRateLimit}).GetAccessLog(), ingressName)
		requireAccessLog(t, adminManager(t).GetAccessLog(), adminName)
	})
	t.Run("두 리스너 모두 받은 경로를 쿼리 문자열 없이 담는 필터가 맨 앞에 있다", func(t *testing.T) {
		for _, manager := range []*hcmv3.HttpConnectionManager{publicManager(t, Settings{}), adminManager(t)} {
			first := manager.GetHttpFilters()[0]
			var c headertometadatav3.Config
			require.NoError(t, first.GetTypedConfig().UnmarshalTo(&c))
			rule := c.GetRequestRules()[0]
			require.Equal(t, ":path", rule.GetHeader())
			require.False(t, rule.GetRemove())
			require.Equal(t, pathMetadata, rule.GetOnHeaderPresent().GetMetadataNamespace())
			require.Equal(t, pathMetadataKey, rule.GetOnHeaderPresent().GetKey())
			require.Equal(t, `^([^?]*).*$`, rule.GetOnHeaderPresent().GetRegexValueRewrite().GetPattern().GetRegex())
			require.Equal(t, `\1`, rule.GetOnHeaderPresent().GetRegexValueRewrite().GetSubstitution())
		}
	})
	t.Run("path 필드는 그 필터가 담은 메타데이터다", func(t *testing.T) {
		for _, f := range AccessLogFields {
			if f.Name == "path" {
				require.Contains(t, f.Format, pathMetadata+":"+pathMetadataKey)
			}
		}
	})
}

func TestExtProcResponseBody(t *testing.T) {
	t.Run("policy 서비스는 응답 본문을 받지 않는다", func(t *testing.T) {
		p := extProc(true)
		require.Equal(t, extprocv3.ProcessingMode_NONE, p.GetProcessingMode().GetResponseBodyMode())
		require.Equal(t, extprocv3.ProcessingMode_SKIP, p.GetProcessingMode().GetResponseHeaderMode())
		require.Empty(t, p.GetRequestAttributes(), "policy 서비스에 클라이언트 주소를 보내지 않는다")
	})
}
