// Package accesslog는 Envoy가 요청마다 표준 출력에 남기는 JSON 접근 로그와, 그 로그의 경로를 담는 필터다.
package accesslog

import (
	accesslogv3 "github.com/envoyproxy/go-control-plane/envoy/config/accesslog/v3"
	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	streamv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/access_loggers/stream/v3"
	headertometadatav3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/header_to_metadata/v3"
	hcmv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/network/http_connection_manager/v3"
	matcherv3 "github.com/envoyproxy/go-control-plane/envoy/type/matcher/v3"
	"google.golang.org/protobuf/types/known/structpb"

	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig/internal/typedconfig"
)

// pathMetadata는 클라이언트가 보낸 경로(쿼리 문자열 제외)를 담는 동적 메타데이터의 이름공간과 키다. 경로를 바꿔 전달하는
// 경로(Kratos로 가는 요청의 layout.IdentityPrefix 제거)에서도 접근 로그에 받은 경로를 남긴다.
const (
	pathMetadata    = "auth.access_log"
	pathMetadataKey = "path"
)

// ReceivedPath는 PathRecorder가 담은 경로를 읽는 CEL 식이다. PathRecorder를 거치지 않은 요청에서는 값이 없어 이 식을 쓴 조건이
// 맞지 않는다.
const ReceivedPath = "metadata.filter_metadata['" + pathMetadata + "']['" + pathMetadataKey + "']"

// Fields는 Envoy가 요청마다 표준 출력에 남기는 접근 로그(JSON 한 줄)의 필드다. listener 필드는 리스너 이름이다.
// 문서의 접근 로그 표가 쓴다.
var Fields = []Field{
	{"time", "%START_TIME(%Y-%m-%dT%H:%M:%S.%3fZ)%", "요청을 받기 시작한 시각(UTC, 밀리초)"},
	{"method", "%REQ(:METHOD)%", "메서드"},
	{"path", "%DYNAMIC_METADATA(" + pathMetadata + ":" + pathMetadataKey + ")%", "클라이언트가 보낸 경로. 쿼리 문자열은 남기지 않는다"},
	{"status", "%RESPONSE_CODE%", "응답 상태"},
	{"client", "%DOWNSTREAM_REMOTE_ADDRESS_WITHOUT_PORT%", "Envoy가 정한 클라이언트 주소"},
	{"request_id", "%REQ(X-REQUEST-ID)%", "Envoy가 만든 X-Request-Id. Kratos와 Hydra의 로그에도 같은 값이 남는다"},
	{"duration_ms", "%DURATION%", "요청을 받기 시작해 응답을 다 보내기까지 걸린 밀리초"},
	{"response_flags", "%RESPONSE_FLAGS%", "Envoy의 응답 플래그(예: 요청 제한 RL, 대상 연결 실패 UF). 없으면 -"},
	{"upstream_cluster", "%UPSTREAM_CLUSTER%", "요청을 전달한 대상(kratos, hydra, consent 등). Envoy가 직접 답했으면 -"},
}

// Config는 listener 리스너의 접근 로그다. 상태 확인 필터가 답한 요청(layout.AlivePath)은 남기지 않는다.
func Config(listener string) []*accesslogv3.AccessLog {
	fields := map[string]*structpb.Value{"listener": structpb.NewStringValue(listener)}
	for _, f := range Fields {
		fields[f.Name] = structpb.NewStringValue(f.Format)
	}
	return []*accesslogv3.AccessLog{{
		Name: "envoy.access_loggers.stdout",
		Filter: &accesslogv3.AccessLogFilter{FilterSpecifier: &accesslogv3.AccessLogFilter_NotHealthCheckFilter{
			NotHealthCheckFilter: &accesslogv3.NotHealthCheckFilter{},
		}},
		ConfigType: &accesslogv3.AccessLog_TypedConfig{TypedConfig: typedconfig.Any(&streamv3.StdoutAccessLog{
			AccessLogFormat: &streamv3.StdoutAccessLog_LogFormat{LogFormat: &corev3.SubstitutionFormatString{
				Format: &corev3.SubstitutionFormatString_JsonFormat{JsonFormat: &structpb.Struct{Fields: fields}},
			}},
		})},
	}}
}

// PathRecorder는 받은 :path에서 쿼리 문자열을 뗀 값을 pathMetadata에 담는 필터다. 경로를 바꾸기 전에 담도록 필터 목록의 맨
// 앞에 둔다.
func PathRecorder() *hcmv3.HttpFilter {
	return typedconfig.Filter("envoy.filters.http.header_to_metadata", &headertometadatav3.Config{
		RequestRules: []*headertometadatav3.Config_Rule{{
			Header: ":path",
			OnHeaderPresent: &headertometadatav3.Config_KeyValuePair{
				MetadataNamespace: pathMetadata,
				Key:               pathMetadataKey,
				RegexValueRewrite: &matcherv3.RegexMatchAndSubstitute{
					Pattern:      &matcherv3.RegexMatcher{Regex: `^([^?]*).*$`},
					Substitution: `\1`,
				},
			},
		}},
	})
}
