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
