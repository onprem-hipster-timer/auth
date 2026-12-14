package cluster

import (
	"net/url"
	"testing"

	tlsv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/transport_sockets/tls/v3"
	"github.com/stretchr/testify/require"
)

func TestURL(t *testing.T) {
	for _, raw := range []string{"https://app.example.com", "https://app.example.com:8443/hooks", "https://10.0.0.5/jwks"} {
		t.Run(raw+" 클러스터는 TLS 1.3까지 쓰고 최소 버전과 키 교환 그룹은 Envoy 기본값을 따른다", func(t *testing.T) {
			u, err := url.Parse(raw)
			require.NoError(t, err)
			socket := URL("target", u).GetTransportSocket()
			require.NotNil(t, socket)
			var tls tlsv3.UpstreamTlsContext
			require.NoError(t, socket.GetTypedConfig().UnmarshalTo(&tls))
			params := tls.GetCommonTlsContext().GetTlsParams()
			require.Equal(t, tlsv3.TlsParameters_TLSv1_3, params.GetTlsMaximumProtocolVersion())
			require.Equal(t, tlsv3.TlsParameters_TLS_AUTO, params.GetTlsMinimumProtocolVersion())
			require.Empty(t, params.GetEcdhCurves())
		})
	}
	for _, raw := range []string{"http://app.example.com/hooks", "http://127.0.0.1:9200/hooks"} {
		t.Run(raw+" 클러스터는 TLS 없이 연결한다", func(t *testing.T) {
			u, err := url.Parse(raw)
			require.NoError(t, err)
			require.Nil(t, URL("target", u).GetTransportSocket())
		})
	}
}
