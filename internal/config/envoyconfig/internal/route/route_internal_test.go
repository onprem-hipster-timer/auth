package route

import (
	"net/http"
	"testing"

	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	routev3 "github.com/envoyproxy/go-control-plane/envoy/config/route/v3"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig/internal/httpfilter"
	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

func TestPublicHostClientAddressHeaders(t *testing.T) {
	for name, o := range map[string]Options{"기본 값": {}, "출처 확인 헤더를 정한 값": {OriginHeader: "x-origin-verify"}} {
		t.Run(name+"은 모든 경로에서 클라이언트 주소 헤더를 지우고 true-client-ip를 Envoy가 정한 주소로 바꾼다", func(t *testing.T) {
			host := PublicHost(o, nil)
			require.Subset(t, host.GetRequestHeadersToRemove(), layout.ClientAddressHeaders)
			require.Contains(t, layout.ClientAddressHeaders, layout.ClientAddressHeader)
			add := host.GetRequestHeadersToAdd()
			require.Len(t, add, 1)
			require.Equal(t, layout.ClientAddressHeader, add[0].GetHeader().GetKey())
			require.Equal(t, "%DOWNSTREAM_REMOTE_ADDRESS_WITHOUT_PORT%", add[0].GetHeader().GetValue())
			require.Equal(t, corev3.HeaderValueOption_OVERWRITE_IF_EXISTS_OR_ADD, add[0].GetAppendAction())
			if o.OriginHeader != "" {
				require.Contains(t, host.GetRequestHeadersToRemove(), o.OriginHeader)
			}
		})
	}
}

func TestPublicHostAdminPrefix(t *testing.T) {
	for name, admin := range map[string][]*routev3.Route{"관리 경로가 없는 값": nil, "관리 경로가 있는 값": AdminOperations(nil)} {
		t.Run(name+"은 Kratos 경로보다 앞에서 관리 접두사 하위 요청에 대소문자 구분 없이 404로 응답한다", func(t *testing.T) {
			for _, r := range PublicHost(Options{}, admin).GetRoutes() {
				match := r.GetMatch()
				require.NotEqual(t, layout.IdentityPrefix, match.GetPrefix(), "Kratos 경로가 404 경로보다 앞에 있음")
				if match.GetPrefix() == layout.AdminPrefix && len(match.GetHeaders()) == 0 {
					require.NotNil(t, match.GetCaseSensitive(), "경로 %v", r)
					require.False(t, match.GetCaseSensitive().GetValue(), "경로 %v", r)
					require.Equal(t, uint32(http.StatusNotFound), r.GetDirectResponse().GetStatus(), "경로 %v", r)
					return
				}
			}
			require.Fail(t, "404 경로가 없음")
		})
	}
}

func TestPublicHostAddressLimit(t *testing.T) {
	limited := func(o Options) []*routev3.Route {
		var list []*routev3.Route
		for _, r := range PublicHost(o, AdminOperations(nil)).GetRoutes() {
			if r.GetMetadata() != nil {
				require.True(t, proto.Equal(httpfilter.AddressLimitRoute(), r.GetMetadata()), "경로 %v", r)
				list = append(list, r)
			}
		}
		return list
	}
	t.Run("주소별 요청 제한을 켜면 설정 변경 제출 경로와 policy 서비스가 검사하는 Kratos 경로에만 표시가 있다", func(t *testing.T) {
		got := limited(Options{LimitAddresses: true})
		require.Len(t, got, 2)
		require.True(t, proto.Equal(settingsSubmitRoute().GetMatch(), got[0].GetMatch()))
		require.True(t, proto.Equal(kratosRoute().GetMatch(), got[1].GetMatch()))
	})
	t.Run("주소별 요청 제한을 끄면 표시가 없다", func(t *testing.T) {
		require.Empty(t, limited(Options{}))
	})
}
