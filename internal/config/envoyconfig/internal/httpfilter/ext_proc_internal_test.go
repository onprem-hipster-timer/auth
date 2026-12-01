package httpfilter

import (
	"testing"

	extprocv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/ext_proc/v3"
	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

func extProcConfig(t *testing.T, limitIdentifiers bool) *extprocv3.ExternalProcessor {
	t.Helper()
	f := ExtProc(limitIdentifiers)
	require.Equal(t, ExtProcName, f.GetName())
	var p extprocv3.ExternalProcessor
	require.NoError(t, f.GetTypedConfig().UnmarshalTo(&p))
	return &p
}

func TestExtProc(t *testing.T) {
	t.Run("policy 서비스는 응답 본문과 클라이언트 주소를 받지 않는다", func(t *testing.T) {
		p := extProcConfig(t, true)
		require.Equal(t, extprocv3.ProcessingMode_NONE, p.GetProcessingMode().GetResponseBodyMode())
		require.Equal(t, extprocv3.ProcessingMode_SKIP, p.GetProcessingMode().GetResponseHeaderMode())
		require.Empty(t, p.GetRequestAttributes())
	})
	t.Run("식별자 키를 받으면 그 이름공간의 동적 메타데이터만 받는다", func(t *testing.T) {
		namespaces := extProcConfig(t, true).GetMetadataOptions().GetReceivingNamespaces()
		require.Equal(t, []string{layout.IdentifierLimitNamespace}, namespaces.GetUntyped())
		require.Empty(t, namespaces.GetTyped())
	})
	t.Run("식별자 키를 받지 않으면 동적 메타데이터를 받지 않는다", func(t *testing.T) {
		require.Nil(t, extProcConfig(t, false).GetMetadataOptions())
	})
}
