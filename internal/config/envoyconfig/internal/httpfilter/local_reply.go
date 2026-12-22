package httpfilter

import (
	"strings"

	accesslogv3 "github.com/envoyproxy/go-control-plane/envoy/config/accesslog/v3"
	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	celv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/access_loggers/filters/cel/v3"
	hcmv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/network/http_connection_manager/v3"

	"github.com/onprem-hipster-timer/auth/internal/apierror"
	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig/internal/accesslog"
	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig/internal/typedconfig"
	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// rateLimitedDetails는 local_ratelimit 필터가 거절한 응답의 응답 코드 상세(%RESPONSE_CODE_DETAILS%)다.
const rateLimitedDetails = "local_rate_limited"

// 상태 확인 응답의 본문. Hydra가 layout.ReadyPath에 200으로 답하는 본문과 모양이 같다.
const (
	healthyBody     = `{"status":"ok"}`
	unavailableBody = `{"status":"unavailable"}`
)

// LocalReplies는 공개 리스너에서 Envoy가 직접 만드는 응답 중 요청 제한 필터가 거절한 응답(rateLimitedDetails)과 상태 확인 응답의 본문을
// JSON으로 바꾼다. 다른 응답과 Kratos, Hydra가 답한 본문은 바꾸지 않는다.
//
// 요청 제한의 본문은 apierror.RateLimited이고 retry_after는 필터가 붙인 Retry-After 값이다. 상태 확인 응답은 layout.AlivePath의 200과,
// layout.AlivePath, layout.ReadyPath의 5xx다. 전달하면서 경로를 바꾸는 요청(layout.IdentityPrefix)과 구분하도록 받은 경로로 고른다.
func LocalReplies() *hcmv3.LocalReplyConfig {
	limited := strings.ReplaceAll(apierror.RateLimited.Template().Body, "%", "%%")
	limited = strings.Replace(limited, "%%d", "%RESP(RETRY-AFTER)%", 1)
	alive, ready := "'"+layout.AlivePath+"'", "'"+layout.ReadyPath+"'"
	return &hcmv3.LocalReplyConfig{Mappers: []*hcmv3.ResponseMapper{
		jsonReply("response.code_details == '"+rateLimitedDetails+"'", limited),
		jsonReply(accesslog.ReceivedPath+" == "+alive+" && response.code == 200", healthyBody),
		jsonReply(accesslog.ReceivedPath+" in ["+alive+", "+ready+"] && response.code >= 500", unavailableBody),
	}}
}

// jsonReply는 CEL 식 when에 맞는 응답의 본문을 형식 문자열 body로 만든 JSON으로 바꾼다.
func jsonReply(when, body string) *hcmv3.ResponseMapper {
	return &hcmv3.ResponseMapper{
		Filter: &accesslogv3.AccessLogFilter{FilterSpecifier: &accesslogv3.AccessLogFilter_ExtensionFilter{
			ExtensionFilter: &accesslogv3.ExtensionFilter{
				Name: "envoy.access_loggers.extension_filters.cel",
				ConfigType: &accesslogv3.ExtensionFilter_TypedConfig{
					TypedConfig: typedconfig.Any(&celv3.ExpressionFilter{Expression: when}),
				},
			},
		}},
		BodyFormatOverride: &corev3.SubstitutionFormatString{
			Format: &corev3.SubstitutionFormatString_TextFormatSource{TextFormatSource: &corev3.DataSource{
				Specifier: &corev3.DataSource_InlineString{InlineString: body},
			}},
			ContentType: "application/json",
		},
	}
}
