package httpfilter

import (
	"net/netip"

	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	setfilterstatecommonv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/common/set_filter_state/v3"
	headertometadatav3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/header_to_metadata/v3"
	jsontometadatav3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/json_to_metadata/v3"
	setfilterstatev3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/set_filter_state/v3"
	hcmv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/network/http_connection_manager/v3"
	matcherv3 "github.com/envoyproxy/go-control-plane/envoy/type/matcher/v3"
	"google.golang.org/protobuf/types/known/structpb"

	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig/internal/typedconfig"
)

// clientMetadataNamespace는 클라이언트 정보 리스너의 필터가 쓰는 동적 메타데이터의 이름공간이고, clientMetadataHost는 연결할
// 호스트.[:포트]를 담는 키다.
const (
	clientMetadataNamespace = "auth.client_metadata"
	clientMetadataHost      = "host"
)

// proxyInfo는 http_11_proxy 전송 소켓이 CONNECT 대상과 프록시 주소를 읽는 filter state의 키다.
const proxyInfo = "envoy.network.transport_socket.http_11_proxy.info"

// ClientMetadataBodyName은 ClientMetadataBody의 이름이다.
const ClientMetadataBodyName = "client_metadata_body"

// ClientMetadataHost는 :path의 첫 세그먼트에 있는 호스트[:포트]를 호스트 끝에 점을 붙여 메타데이터에 담는 필터다. 끝에 점이 있는 이름은
// 프록시가 검색 도메인을 붙이지 않고 그대로 푼다. ClientMetadataProxy보다 앞에 둔다.
func ClientMetadataHost() *hcmv3.HttpFilter {
	return typedconfig.Filter("client_metadata_host", &headertometadatav3.Config{
		RequestRules: []*headertometadatav3.Config_Rule{{
			Header: ":path",
			OnHeaderPresent: &headertometadatav3.Config_KeyValuePair{
				MetadataNamespace: clientMetadataNamespace,
				Key:               clientMetadataHost,
				RegexValueRewrite: &matcherv3.RegexMatchAndSubstitute{
					Pattern: &matcherv3.RegexMatcher{Regex: `^/([^/:]+)(:[0-9]+)?/.*$`}, Substitution: `\1.\2`,
				},
			},
		}},
	})
}

// ClientMetadataProxy는 업스트림 연결이 proxy에 ClientMetadataHost가 담은 호스트.[:포트]로 가는 CONNECT를 요청하게 하는 필터다. 포트가 없으면
// Envoy가 443을 붙인다.
func ClientMetadataProxy(proxy netip.AddrPort) *hcmv3.HttpFilter {
	target := "%DYNAMIC_METADATA(" + clientMetadataNamespace + ":" + clientMetadataHost + ")%," + proxy.String()
	return typedconfig.Filter("client_metadata_proxy", &setfilterstatev3.Config{
		OnRequestHeaders: []*setfilterstatecommonv3.FilterStateValue{{
			Key: &setfilterstatecommonv3.FilterStateValue_ObjectKey{ObjectKey: proxyInfo},
			Value: &setfilterstatecommonv3.FilterStateValue_FormatString{FormatString: &corev3.SubstitutionFormatString{
				Format: &corev3.SubstitutionFormatString_TextFormatSource{TextFormatSource: &corev3.DataSource{
					Specifier: &corev3.DataSource_InlineString{InlineString: target},
				}},
			}},
		}},
	})
}

// ClientMetadataBody는 응답 본문을 다 받은 뒤에 넘기게 하는 필터다. 본문을 JSON으로 읽으려고 모으므로 연결 버퍼 상한을 넘는 응답은 넘기지
// 않는다. 읽은 결과는 쓰지 않고, 본문은 Content-Type이나 JSON 여부와 상관없이 그대로 넘긴다.
func ClientMetadataBody() *hcmv3.HttpFilter {
	record := func(result string) *jsontometadatav3.JsonToMetadata_KeyValuePair {
		return &jsontometadatav3.JsonToMetadata_KeyValuePair{
			MetadataNamespace: clientMetadataNamespace, Key: "keys",
			ValueType: &jsontometadatav3.JsonToMetadata_KeyValuePair_Value{Value: structpb.NewStringValue(result)},
		}
	}
	return typedconfig.Filter(ClientMetadataBodyName, &jsontometadatav3.JsonToMetadata{
		ResponseRules: &jsontometadatav3.JsonToMetadata_MatchRules{
			Rules: []*jsontometadatav3.JsonToMetadata_Rule{{
				Selectors: []*jsontometadatav3.JsonToMetadata_Selector{{
					Selector: &jsontometadatav3.JsonToMetadata_Selector_Key{Key: "keys"},
				}},
				OnMissing: record("missing"), OnError: record("error"),
			}},
			AllowEmptyContentType:  true,
			AllowContentTypesRegex: &matcherv3.RegexMatcher{Regex: ".*"},
		},
	})
}
