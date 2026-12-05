package envvar

import (
	"net"
	"strconv"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// ClientIDMetadataProxy는 policy 서비스가 Client ID Metadata Document를 가져올 때 거치는 프록시의 주소다. 기본값은 배포 구성의
// Smokescreen이 받는 주소(layout.ProxyHost:layout.ProxyPort)다.
var ClientIDMetadataProxy = Var{
	Name:    "CLIENT_ID_METADATA_PROXY",
	Default: net.JoinHostPort(layout.ProxyHost, strconv.Itoa(layout.ProxyPort)),
	Effect: "Client ID Metadata Document를 가져올 때 거치는 HTTP CONNECT 프록시의 `호스트:포트`. 기본값은 배포 구성의 " +
		"Smokescreen이 받는 주소다. 문서는 언제나 이 프록시를 거쳐 가져온다. 시작 시 검증하지 않으며, 연결할 수 없는 주소이면 " +
		"문서를 가져오지 못한다",
}

// ClientIDMetadataEnabled는 client_id가 https 주소인 클라이언트를 그 주소의 Client ID Metadata Document로 받는지다. policy 서비스와
// Envoy 설정 생성이 함께 읽는다.
var ClientIDMetadataEnabled = Var{
	Name:    "CLIENT_ID_METADATA_ENABLED",
	Default: "false",
	Effect: "client_id가 `https://`로 시작하는 OAuth 2.0 클라이언트를 그 주소의 Client ID Metadata Document로 받을지 여부. " +
		"`true`, `false`, `1`, `0` 등을 지정한다. 켜면 policy 서비스가 인가 요청마다 문서를 확인하고 Hydra에 같은 공개 " +
		"클라이언트를 만들거나 바꾸며, Envoy가 토큰 요청도 policy 서비스를 거쳐 Hydra로 전달한다. 해석할 수 없는 값이면 실행되지 않는다",
}
