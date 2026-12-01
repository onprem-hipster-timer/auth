package httpfilter

import (
	"strings"

	accesslogv3 "github.com/envoyproxy/go-control-plane/envoy/config/accesslog/v3"
	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	celv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/access_loggers/filters/cel/v3"
	hcmv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/network/http_connection_manager/v3"

	"github.com/onprem-hipster-timer/auth/internal/apierror"
	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig/internal/typedconfig"
)

// rateLimitedDetails는 local_ratelimit 필터가 거절한 응답의 응답 코드 상세(%RESPONSE_CODE_DETAILS%)다.
const rateLimitedDetails = "local_rate_limited"

// RateLimitedReply는 요청 제한 필터가 거절한 응답(rateLimitedDetails)의 본문을 apierror.RateLimited로 바꾼다. retry_after는
// 필터가 붙인 Retry-After 값이다. 다른 로컬 응답은 바꾸지 않는다.
func RateLimitedReply() *hcmv3.LocalReplyConfig {
	body := strings.ReplaceAll(apierror.RateLimited.Template().Body, "%", "%%")
	body = strings.Replace(body, "%%d", "%RESP(RETRY-AFTER)%", 1)
	return &hcmv3.LocalReplyConfig{Mappers: []*hcmv3.ResponseMapper{{
		Filter: &accesslogv3.AccessLogFilter{FilterSpecifier: &accesslogv3.AccessLogFilter_ExtensionFilter{
			ExtensionFilter: &accesslogv3.ExtensionFilter{
				Name: "envoy.access_loggers.extension_filters.cel",
				ConfigType: &accesslogv3.ExtensionFilter_TypedConfig{TypedConfig: typedconfig.Any(&celv3.ExpressionFilter{
					Expression: "response.code_details == '" + rateLimitedDetails + "'",
				})},
			},
		}},
		BodyFormatOverride: &corev3.SubstitutionFormatString{
			Format: &corev3.SubstitutionFormatString_TextFormatSource{TextFormatSource: &corev3.DataSource{
				Specifier: &corev3.DataSource_InlineString{InlineString: body},
			}},
			ContentType: "application/json",
		},
	}}}
}
