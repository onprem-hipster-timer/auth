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

// ClientIDMetadataResolver는 policy 서비스가 Client ID Metadata Document 주소의 호스트 이름을 푸는 DNS over HTTPS 주소다.
var ClientIDMetadataResolver = Var{
	Name: "CLIENT_ID_METADATA_RESOLVER",
	Effect: "Client ID Metadata Document 주소의 호스트 이름을 푸는 DNS over HTTPS(RFC 8484) 주소(예: " +
		"`https://dns.example.net/dns-query`). 설정하면 문서 주소의 호스트 이름을 이 주소에만 A, AAAA로 묻고, 사용할 수 있는 " +
		"주소로 답하지 않은 이름의 문서는 가져오지 않는다. 이 주소의 호스트 이름은 시스템의 이름 풀이로 풀고, 요청은 " +
		"Smokescreen을 거치지 않는다. 설정하지 않으면 시스템의 이름 풀이를 쓴다. 사용자 정보, 프래그먼트가 없는 https 주소가 " +
		"아니면 실행되지 않는다",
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
