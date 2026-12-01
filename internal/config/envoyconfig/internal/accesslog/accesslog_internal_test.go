package accesslog

import (
	"testing"

	streamv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/access_loggers/stream/v3"
	headertometadatav3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/header_to_metadata/v3"
	"github.com/stretchr/testify/require"
)

func TestConfig(t *testing.T) {
	t.Run("상태 확인 요청을 뺀 요청마다 Fields와 리스너 이름을 JSON 한 줄로 표준 출력에 남긴다", func(t *testing.T) {
		logs := Config("x")
		require.Len(t, logs, 1)
		require.NotNil(t, logs[0].GetFilter().GetNotHealthCheckFilter())
		var stdout streamv3.StdoutAccessLog
		require.NoError(t, logs[0].GetTypedConfig().UnmarshalTo(&stdout))
		fields := stdout.GetLogFormat().GetJsonFormat().GetFields()
		require.Len(t, fields, len(Fields)+1)
		require.Equal(t, "x", fields["listener"].GetStringValue())
		for _, f := range Fields {
			require.Equal(t, f.Format, fields[f.Name].GetStringValue(), f.Name)
			require.NotContains(t, f.Format, "%PATH", "%s는 경로를 바꾼 뒤의 :path나 쿼리 문자열을 남기지 않는다", f.Name)
			require.NotContains(t, f.Format, ":PATH", f.Name)
		}
	})
	t.Run("path 필드는 PathRecorder가 담은 메타데이터다", func(t *testing.T) {
		for _, f := range Fields {
			if f.Name == "path" {
				require.Contains(t, f.Format, pathMetadata+":"+pathMetadataKey)
			}
		}
	})
}

func TestPathRecorder(t *testing.T) {
	t.Run("받은 :path를 쿼리 문자열 없이 메타데이터에 담고 헤더는 그대로 둔다", func(t *testing.T) {
		var c headertometadatav3.Config
		require.NoError(t, PathRecorder().GetTypedConfig().UnmarshalTo(&c))
		rule := c.GetRequestRules()[0]
		require.Equal(t, ":path", rule.GetHeader())
		require.False(t, rule.GetRemove())
		require.Equal(t, pathMetadata, rule.GetOnHeaderPresent().GetMetadataNamespace())
		require.Equal(t, pathMetadataKey, rule.GetOnHeaderPresent().GetKey())
		require.Equal(t, `^([^?]*).*$`, rule.GetOnHeaderPresent().GetRegexValueRewrite().GetPattern().GetRegex())
		require.Equal(t, `\1`, rule.GetOnHeaderPresent().GetRegexValueRewrite().GetSubstitution())
	})
}
