package envvar

import (
	"fmt"
	"net"
	"net/netip"
	"strconv"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// ClientIDMetadataProxy는 Envoy가 Client ID Metadata Document와 클라이언트의 키(jwks_uri)를 가져올 때 거치는 프록시의 주소다. 기본값은
// 배포 구성의 Smokescreen이 받는 주소(layout.ProxyHost:layout.ProxyPort)다.
var ClientIDMetadataProxy = Var{
	Name:    "CLIENT_ID_METADATA_PROXY",
	Default: net.JoinHostPort(layout.ProxyHost, strconv.Itoa(layout.ProxyPort)),
	Effect: "Envoy가 Client ID Metadata Document와 클라이언트의 키(`jwks_uri`)를 가져올 때 거치는 HTTP CONNECT 프록시의 " +
		"`IP 주소:포트`. 기본값은 배포 구성의 Smokescreen이 받는 주소다. 문서와 키는 언제나 이 프록시를 거쳐 가져오고, 호스트 이름은 " +
		"이 프록시가 푼다. `CLIENT_ID_METADATA_ENABLED`를 켰을 때 IP 주소와 포트가 아니면 실행되지 않는다. 연결할 수 없는 " +
		"주소이면 문서와 키를 가져오지 못한다",
}

// ProxyAddress는 CLIENT_ID_METADATA_PROXY를 IP 주소와 포트로 읽는다. Envoy는 프록시의 이름을 풀지 않으므로 이름은 받지 않는다.
func ProxyAddress() (string, error) {
	proxy, err := netip.ParseAddrPort(ClientIDMetadataProxy.Value())
	if err != nil || proxy.Port() == 0 || proxy.Addr().Zone() != "" {
		return "", fmt.Errorf("%s가 IP 주소와 포트(예: %s)가 아님", ClientIDMetadataProxy.Name, ClientIDMetadataProxy.Default)
	}
	return proxy.String(), nil
}

// ClientIDMetadataResolver는 Smokescreen이 Client ID Metadata Document 주소와 jwks_uri 주소의 호스트 이름을 푸는 DNS over HTTPS
// 주소다. policy 서비스와 Envoy, Smokescreen 설정 생성이 함께 읽는다.
var ClientIDMetadataResolver = Var{
	Name: "CLIENT_ID_METADATA_RESOLVER",
	Effect: "Client ID Metadata Document 주소와 그 문서의 `jwks_uri` 주소의 호스트 이름을 푸는 DNS over HTTPS(RFC 8484) 주소(예: " +
		"`https://dns.example.net/dns-query`). 설정하면 배포 구성의 Smokescreen이 두 호스트 이름을 policy 서비스와 Envoy를 거쳐 " +
		"이 주소에 묻고 답한 주소로만 연결한다. 주소로 답하지 않은 이름에는 연결하지 않는다. 이 주소에는 Envoy가 시스템의 이름 풀이로 " +
		"호스트 이름을 풀어 Smokescreen을 거치지 않고 연결한다. 설정하지 않으면 Smokescreen이 시스템의 이름 풀이를 쓴다. 사용자 정보, 프래그먼트가 " +
		"없는 https 주소가 아니면 실행되지 않는다",
}

// ClientIDMetadataNewDomainResolver는 policy 서비스가 client_id 주소의 호스트를 묻는 DNS over HTTPS 주소다. policy 서비스와 Envoy 설정
// 생성이 함께 읽는다.
var ClientIDMetadataNewDomainResolver = Var{
	Name: "CLIENT_ID_METADATA_NEW_DOMAIN_RESOLVER",
	Effect: "최근 등록한 도메인에는 주소로 답하지 않는 DNS over HTTPS(RFC 8484) resolver의 주소. 설정하면 Client ID Metadata " +
		"Document를 새로 받을 때마다 `client_id` 주소의 호스트를 이 주소에 A, AAAA로 묻고, 사용할 수 있는 주소로 " +
		"답하지 않으면 인가 화면에 최근 등록한 도메인이라고 알린다. 묻지 못하면 확인하지 못한 것으로 두며 인가를 막지 않는다. " +
		"이 주소에는 Envoy가 시스템의 이름 풀이로 호스트 이름을 풀어 Smokescreen을 거치지 않고 연결한다. 사용자 정보, 프래그먼트가 없는 " +
		"https 주소가 아니면 실행되지 않는다",
}

// ClientIDMetadataTrustedClients는 인가 화면이 이름을 보여 주는 client_id 주소다.
var ClientIDMetadataTrustedClients = Var{
	Name: "CLIENT_ID_METADATA_TRUSTED_CLIENTS",
	Effect: "인가 화면이 문서의 `client_name`을 클라이언트 이름으로 보여 주는 `client_id` 주소(쉼표로 구분). 글자 그대로 같은 " +
		"`client_id`만 맞는다. 이 클라이언트의 문서는 모든 클라이언트를 합친 1분 상한에 세지 않는다. 루프백 redirect URI로 온 " +
		"인가 요청에는 이름을 보여 주지 않는다. `client_id`로 받지 않는 주소나 빈 항목이 있으면 실행되지 않는다",
}

// ClientIDMetadataReadScope와 ClientIDMetadataWriteScope는 client_id가 https 주소인 클라이언트가 요청할 수 있는 scope다.
var (
	ClientIDMetadataReadScope = Var{
		Name:    "CLIENT_ID_METADATA_READ_SCOPE",
		Default: "mcp:read",
		Effect: "`client_id`가 https 주소인 클라이언트가 요청할 수 있는 읽기 scope. 요청하면 인가 화면에서 허용할 때 함께 준다. " +
			"scope 이름으로 쓸 수 없는 값, `offline_access`, `offline`, `openid`, 쓰기 scope와 같은 값이면 실행되지 않는다",
	}
	ClientIDMetadataWriteScope = Var{
		Name:    "CLIENT_ID_METADATA_WRITE_SCOPE",
		Default: "mcp:write",
		Effect: "`client_id`가 https 주소인 클라이언트가 요청할 수 있는 쓰기 scope. 요청해도 사용자가 인가 화면에서 켰을 때만 " +
			"준다. scope 이름으로 쓸 수 없는 값, `offline_access`, `offline`, `openid`, 읽기 scope와 같은 값이면 실행되지 않는다",
	}
)

// ClientIDMetadataOptInScopes는 client_id가 https 주소인 클라이언트가 요청할 수 있고 사용자가 하나씩 켜는 scope다.
var ClientIDMetadataOptInScopes = Var{
	Name: "CLIENT_ID_METADATA_OPT_IN_SCOPES",
	Effect: "`client_id`가 https 주소인 클라이언트가 요청할 수 있는 선택 scope(쉼표로 구분). 요청한 선택 scope는 사용자가 인가 " +
		"화면에서 하나씩 켰을 때만 준다. 비워 두면 선택 scope가 없다. 빈 항목, scope 이름으로 쓸 수 없는 값, `offline_access`, " +
		"`offline`, `openid`, 읽기 scope나 쓰기 scope와 같은 값, 두 번 적은 값이 있으면 실행되지 않는다",
}

// ClientIDMetadataResources는 client_id가 https 주소인 클라이언트가 인가 요청의 resource로 지정할 수 있는 값이다.
var ClientIDMetadataResources = Var{
	Name: "CLIENT_ID_METADATA_RESOURCES",
	Effect: "`client_id`가 https 주소인 클라이언트가 인가 요청의 `resource`로 지정할 수 있는 값(쉼표로 구분, 예: " +
		"`https://mcp.example.com/mcp`). 리소스 서버가 공개하는 `resource` 값과 글자 그대로 같아야 한다. 이 클라이언트의 인가 " +
		"요청은 이 중 하나 이상을 `resource`로 지정해야 하며, 지정하지 않거나 목록에 없는 값을 지정하면 `invalid_target`으로 " +
		"거부한다. 지정한 값이 액세스 토큰의 `aud`가 된다. 비워 두면 이 클라이언트의 인가 요청은 모두 거부된다. 프래그먼트가 " +
		"없는 https 절대 주소가 아니거나 빈 항목이 있으면 실행되지 않는다",
}

// ClientIDMetadataEnabled는 client_id가 https 주소인 클라이언트를 그 주소의 Client ID Metadata Document로 받는지다. policy 서비스와
// Envoy 설정 생성이 함께 읽는다.
var ClientIDMetadataEnabled = Var{
	Name:    "CLIENT_ID_METADATA_ENABLED",
	Default: off,
	Effect: "client_id가 `https://`로 시작하는 OAuth 2.0 클라이언트를 그 주소의 Client ID Metadata Document로 받을지 여부. " +
		"`true`, `false`, `1`, `0` 등을 지정한다. 켜면 policy 서비스가 인가 요청마다 문서를 확인하고 Hydra에 같은 공개 " +
		"클라이언트를 만들거나 바꾸며, Envoy가 토큰 요청도 policy 서비스를 거쳐 Hydra로 전달한다. `/health/alive`와 " +
		"`/health/ready`는 Smokescreen이 연결을 받는지도 확인한다. 해석할 수 없는 값이면 실행되지 않는다",
}

// ClientIDMetadataFailureGrace와 ClientIDMetadataMaxStaleAge는 마지막으로 문서를 읽은 때부터 세는 기간이다.
var (
	ClientIDMetadataFailureGrace = Var{
		Name: "CLIENT_ID_METADATA_FAILURE_GRACE", Default: "24h",
		Effect: "문서를 받지 못하거나 문서가 유효하지 않을 때의 유예 기간. 0보다 긴 기간으로 지정한다",
	}
	ClientIDMetadataMaxStaleAge = Var{
		Name: "CLIENT_ID_METADATA_MAX_STALE_AGE", Default: "168h",
		Effect: "일시적으로 문서를 받지 못할 때 등록한 값을 쓰는 기간의 상한. `CLIENT_ID_METADATA_FAILURE_GRACE` 이상으로 지정한다",
	}
)
