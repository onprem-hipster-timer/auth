// Package layout은 Envoy 설정(cmd/envoyconfig)과 policy 서비스(cmd/policy), 문서의 값 표(cmd/docgen)가 함께 쓰는 주소·경로와
// Envoy의 시간·본문 상한이다. 모든 프로세스는 한 인스턴스 안에서 localhost를 나눠 쓴다.
package layout

import (
	"net/http"
	"regexp"
	"strings"
	"time"
)

// 프로세스마다 받는 주소와 포트.
const (
	// ListenHost와 ListenPort는 Envoy가 받는 주소다.
	ListenHost = "0.0.0.0"
	ListenPort = 8080

	// PolicyHost와 PolicyPort는 Envoy가 ext_proc로 묻는 policy 서비스(gRPC)의 주소다.
	PolicyHost = "127.0.0.1"
	PolicyPort = 9000

	// KratosHost, KratosPort, HydraHost, HydraPort는 프록시 대상의 주소다.
	KratosHost = "127.0.0.1"
	KratosPort = 4433
	HydraHost  = "127.0.0.1"
	HydraPort  = 4444

	// AdminListenHost와 AdminListenPort는 관리 리스너(AUTH_ADMIN_LISTEN을 설정했을 때)의 주소다.
	AdminListenHost = "0.0.0.0"
	AdminListenPort = 8081

	// ConsentHost와 ConsentPort는 인가 서비스(cmd/policy consent)가 받는 주소다.
	ConsentHost = "127.0.0.1"
	ConsentPort = 9001

	// KratosAdminHost와 KratosAdminPort는 Kratos 관리 API의 주소다.
	KratosAdminHost = "127.0.0.1"
	KratosAdminPort = 4434

	// HydraAdminHost와 HydraAdminPort는 Hydra 관리 API의 주소다. Kratos가 브라우저 로그인 뒤 Hydra의 로그인 요청을, 인가 서비스가
	// 인가 요청을 이곳에서 처리한다.
	HydraAdminHost = "127.0.0.1"
	HydraAdminPort = 4445

	// KratosHookListenHost와 KratosHookListenPort는 Kratos가 애플리케이션 훅을 보내는 Envoy 훅 리스너(KRATOS_HOOK_URL을 설정했을 때)의
	// 주소다. 루프백 주소라 같은 네트워크 네임스페이스의 프로세스만 연결할 수 있다.
	KratosHookListenHost = "127.0.0.1"
	KratosHookListenPort = 8082

	// ClientMetadataListenHost와 ClientMetadataListenPort는 policy 서비스가 Client ID Metadata Document를, Hydra가 private_key_jwt
	// 클라이언트의 키(문서의 jwks_uri)를 요청하는 Envoy 클라이언트 정보 리스너(CLIENT_ID_METADATA_ENABLED를 켰을 때)의 주소다. 루프백
	// 주소라 같은 네트워크 네임스페이스의 프로세스만 연결할 수 있다.
	ClientMetadataListenHost = "127.0.0.1"
	ClientMetadataListenPort = 8083

	// DoHListenHost와 DoHListenPort는 policy 서비스가 DNS over HTTPS 질의를 보내는 Envoy DNS over HTTPS 리스너
	// (CLIENT_ID_METADATA_RESOLVER나 CLIENT_ID_METADATA_NEW_DOMAIN_RESOLVER를 설정했을 때)의 주소다. 루프백 주소라 같은 네트워크
	// 네임스페이스의 프로세스만 연결할 수 있다.
	DoHListenHost = "127.0.0.1"
	DoHListenPort = 8084

	// ProxyHost와 ProxyPort는 Client ID Metadata Document와 클라이언트의 키를 가져오는 연결이 거치는 Smokescreen(HTTP CONNECT
	// 프록시)이 받는 주소다.
	ProxyHost = "127.0.0.1"
	ProxyPort = 4750

	// ResolverHost와 ResolverPort는 Smokescreen이 호스트 이름을 묻고 policy 서비스가 DNS over HTTPS로 넘기는 UDP 주소다
	// (CLIENT_ID_METADATA_RESOLVER를 설정했을 때).
	ResolverHost = "127.0.0.1"
	ResolverPort = 9003

	// HookClientHost와 HookClientPort는 Envoy 훅 리스너가 ext_proc로 훅 요청 토큰을 묻는 hook-client(cmd/policy hook-client,
	// gRPC)의 주소다.
	HookClientHost = "127.0.0.1"
	HookClientPort = 9002
)

// HydraAuthPath는 Hydra 공개 API의 인가 엔드포인트 경로다. Envoy는 이 경로(끝 슬래시 하나까지 같은 경로로 본다)의 요청을
// policy 서비스를 거쳐 Hydra로 전달하고, policy 서비스는 Hydra가 클라이언트에 보내는 인가 응답에 iss를 더한다(RFC 9207).
const HydraAuthPath = "/oauth2/auth"

// DiscoveryPaths는 Hydra가 같은 authorization server metadata 문서로 응답하는 경로다. Envoy는 이 경로(끝 슬래시 하나까지 같은
// 경로로 본다)의 요청을 policy 서비스를 거쳐 Hydra로 전달하고, policy 서비스는 문서에서 전달하지 않는
// 엔드포인트의 필드를 빼고 새 필드를 더한다.
var DiscoveryPaths = []string{"/.well-known/openid-configuration", "/.well-known/oauth-authorization-server"}

// HydraTokenPath는 Hydra 공개 API의 토큰 엔드포인트 경로다. hook-client가 훅 클라이언트의 액세스 토큰을 이곳에서 받는다.
const HydraTokenPath = "/oauth2/token" //nolint:gosec // 경로이고 비밀 값이 아니다

// HydraPaths는 HydraAuthPath, DiscoveryPaths, HydraTokenPath 말고 Envoy가 Hydra 공개 API로 전달하는 경로다. 끝 슬래시 하나까지 같은
// 경로로 보고, 메서드는 Hydra가 가린다. Hydra의 그 밖의 경로는 전달하지 않는다. Hydra가 브라우저를 보내는 화면 중 오류 화면만
// deploy/가 주소(urls.error)를 정하지 않아 Hydra의 화면(/oauth2/fallbacks/error)을 쓴다.
var HydraPaths = []string{
	"/.well-known/jwks.json",
	"/oauth2/revoke",
	"/oauth2/sessions/logout",
	"/userinfo",
	"/oauth2/fallbacks/error",
}

// 훅 클라이언트 파일. config가 HookClientDir에 쓰고, KRATOS_HOOK_URL을 설정하지 않았으면 빈 파일로 쓴다. hook-client가
// HookClientFile의 클라이언트를 Hydra에 등록하고 그 클라이언트로 토큰을 받는다.
const (
	HookClientDir  = "/hook-client"
	HookClientFile = "client.json"
)

// AdminPrefix로 시작하는 경로 중 AdminOperations에 있는 요청만 관리 리스너와 토큰을 확인하는 공개 리스너의 관리 경로가
// Kratos 관리 API나 Hydra 관리 API로 전달한다(IdentityPrefix를 뗀 경로). 그 밖의 AdminPrefix 하위 요청에는 Envoy가 404로 응답하고, 관리 경로를
// 설정하지 않은 공개 리스너는 AdminPrefix 하위 요청 모두에 404로 응답한다.
const AdminPrefix = IdentityPrefix + "admin/"

// AdminOperations는 관리 경로가 전달하는 요청 전부다. 메서드와 경로(Envoy가 정규화한 경로, 대소문자 구분)가 모두 같아야 한다.
var AdminOperations = []AdminOperation{
	{Method: http.MethodPost, Path: "/admin/identities", Description: "identity 생성"},
	{
		Method: http.MethodGet, Path: "/admin/identities", Query: true,
		Description: "identity 목록 조회(쿼리 문자열의 page_size, page_token으로 페이지 이동)",
	},
	{Method: http.MethodDelete, Path: "/admin/identities/{id}", Description: "identity 삭제"},
	{Method: http.MethodDelete, Path: "/admin/identities/{id}/sessions", Description: "identity의 세션 모두 만료"},
	{
		Method: http.MethodDelete, Path: "/admin/oauth2/auth/sessions/consent", Query: true, Hydra: true,
		Description: "subject의 클라이언트 승인과 그 승인으로 발급한 토큰 철회(쿼리 문자열의 subject, all, client)",
	},
	{
		Method: http.MethodDelete, Path: "/admin/oauth2/auth/sessions/login", Query: true, Hydra: true,
		Description: "subject의 Hydra 로그인 세션 철회(쿼리 문자열의 subject)",
	},
}

// AdminPathRegex는 op의 요청 :path(경로?쿼리 문자열)에 맞는 RE2 정규 표현식이다.
func AdminPathRegex(op AdminOperation) string {
	pattern := regexp.QuoteMeta(strings.TrimSuffix(IdentityPrefix, "/") + op.Path)
	pattern = strings.ReplaceAll(pattern, regexp.QuoteMeta("{id}"), `[^/?%#]+`)
	if op.Query {
		pattern += `(\?.*)?`
	}
	return "^" + pattern + "$"
}

// ConsentPath와 그 하위 경로(ConsentPath 뒤에 /)는 경로 그대로 인가 서비스로 간다(대소문자 구분). Hydra의 인가 화면 주소는
// AUTH_PUBLIC_URL 뒤에 ConsentPath를 붙인 값이다.
const ConsentPath = "/consent"

// ApprovalsPath는 사용자가 승인한 클라이언트의 목록과 철회를 받는 인가 서비스의 경로다. ConsentPath의 하위 경로라 Envoy가 인가
// 서비스로 전달한다.
const ApprovalsPath = ConsentPath + "/approvals"

// LogoutPath는 Hydra가 로그아웃 요청에서 브라우저를 보내는 인가 서비스의 경로다. Hydra의 로그아웃 화면 주소(urls.logout)는
// AUTH_PUBLIC_URL 뒤에 LogoutPath를 붙인 값이다. ConsentPath의 하위 경로라 Envoy가 인가 서비스로 전달한다.
const LogoutPath = ConsentPath + "/logout"

// ToConsent는 :path(경로?쿼리 문자열)가 인가 서비스로 가는 경로인지 답한다.
func ToConsent(path string) bool {
	p, _, _ := strings.Cut(path, "?")
	return p == ConsentPath || strings.HasPrefix(p, ConsentPath+"/")
}

// RefreshHookPath는 Hydra가 리프레시 토큰으로 토큰을 갱신할 때마다 인가 서비스(ConsentHost:ConsentPort)에 POST하는
// 경로다(internal/config/hydraconfig가 만드는 oauth2.refresh_token_hook). ConsentPath 밖의 경로라 Envoy는 이 경로를 인가 서비스로 전달하지 않는다.
const RefreshHookPath = "/hooks/refresh-token"

// IdentityPrefix로 시작하는 경로는 접두사를 뗀 경로(앞의 /는 남긴다)로 Kratos에, ConsentPath와 그 하위 경로는 인가 서비스로
// 간다. Envoy가 정규화한 경로를 대소문자까지 같게 비교한다.
const IdentityPrefix = "/identity/"

// KratosPath는 :path(경로?쿼리 문자열)가 IdentityPrefix로 시작하면 접두사를 뗀 Kratos 쪽 :path를 돌려준다.
func KratosPath(path string) (string, bool) {
	rest, ok := strings.CutPrefix(path, IdentityPrefix)
	if !ok {
		return "", false
	}
	return "/" + rest, true
}

// Kratos 셀프서비스 제출 경로. policy 서비스는 요청 경로를 소문자·끝 슬래시 없이 바꿔 이 값과 비교한다.
const (
	SettingsSubmitPath     = "/self-service/settings"
	LoginSubmitPath        = "/self-service/login"
	RegistrationSubmitPath = "/self-service/registration"
	VerificationSubmitPath = "/self-service/verification"
	RecoverySubmitPath     = "/self-service/recovery"
)

// SettingsSubmitRemovedHeaders는 Envoy가 설정 변경의 GET 이외 요청에서 제거하는 헤더다(설정 변경은 policy 서비스가 검사한
// X-Session-Token이나 Cookie의 세션으로만 처리된다).
var SettingsSubmitRemovedHeaders = []string{"authorization"}

// MessageTimeout은 Envoy가 policy 서비스의 한 메시지 답을 기다리는 시간이다. policy 서비스가 한 메시지에 답하기까지 걸리는 가장 긴 시간보다 길게 둔다:
// 게스트 세션의 설정 제출은 whoami(연결 3초 + 응답 15초) 다음에 Turnstile 확인(연결 3초 + 응답 5초)을 한다.
// 응답 단계의 메일 제출 훅 요청은 최대 10초다.
const MessageTimeout = 27 * time.Second

// Envoy가 Kratos에 연결하는 시간과 응답을 기다리는 시간.
const (
	KratosConnectTimeout  = 3 * time.Second
	KratosResponseTimeout = 15 * time.Second
)

// Envoy 훅 리스너가 애플리케이션에 연결하는 시간과 응답을 기다리는 시간.
const (
	KratosHookConnectTimeout  = 3 * time.Second
	KratosHookResponseTimeout = 10 * time.Second
)

// Envoy 클라이언트 정보 리스너가 문서와 키를 받는 상한. ClientMetadataConnectTimeout은 프록시와 TLS 연결까지, ClientDocumentTimeout과
// ClientKeysTimeout은 연결을 포함해 응답이 끝날 때까지 기다리는 시간이다. Hydra는 실패한 키 요청을 몇 번 더 보내므로, 토큰 요청이 그 뒤에도
// 응답을 받도록 ClientKeysTimeout을 짧게 둔다. ClientKeysMaxBytes는 받는 키 응답 본문의 크기다.
const (
	ClientMetadataConnectTimeout = 3 * time.Second
	ClientDocumentTimeout        = 5 * time.Second
	ClientKeysTimeout            = 2 * time.Second
	ClientKeysMaxBytes           = 32 << 10
)

// Envoy 클라이언트 정보 리스너가 1초에 넘기는 키 요청의 상한. ClientKeysPerHost는 호스트[:포트]마다, ClientKeysTotal은 모두 합한
// 수이고, 그만큼은 연달아 넘긴다. 동시에 열려 있는 키 요청은 연달아 넘긴 것과 ClientKeysTimeout(2초) 동안 다시 채워 넘긴 것을
// 합해 ClientKeysTotal의 세 배까지여서, 프록시가 동시에 여는 터널(clientid.MaxConcurrentFetches)에 문서 요청의 몫이 남는다.
// ClientKeysLimitHosts는 세는 값을 기억하는 호스트의 최대 개수다.
const (
	ClientKeysPerHost    = 2
	ClientKeysTotal      = 4
	ClientKeysLimitHosts = 1000
)

// DNS over HTTPS 리스너가 CLIENT_ID_METADATA_RESOLVER와 CLIENT_ID_METADATA_NEW_DOMAIN_RESOLVER에 전달하는 요청의 경로다.
const (
	DoHResolverPath          = "/resolver"
	DoHNewDomainResolverPath = "/new-domain-resolver"
)

// DNS over HTTPS 질의의 상한. DoHTimeout은 policy 서비스가 질의 하나의 답을 기다리는 시간이고, Envoy가 resolver의 이름을 푸는 시간, 연결하는
// 시간, 응답이 끝날 때까지 기다리는 시간 각각의 상한이다. Envoy는 DoHIdleTimeout 동안 질의가 없으면 연결을 닫고 풀어 둔 주소를 버린다.
// DoHMaxResponseBytes는 받는 응답 본문의 크기다. 주소 질의 하나의 답에 넉넉하고 DNS 메시지 상한(65535바이트)보다 훨씬 작다.
const (
	DoHTimeout          = 3 * time.Second
	DoHIdleTimeout      = 10 * time.Second
	DoHMaxResponseBytes = 4096
)

// ClientDocumentUserAgent는 policy 서비스가 보내는 문서 요청의 User-Agent다. 클라이언트 정보 리스너가 이 값으로 문서 요청과 키 요청을
// 가른다.
const ClientDocumentUserAgent = "client-id-metadata-fetcher"

// hook-client가 훅 요청 하나의 토큰을 내주기까지 기다리는 시간(앞선 요청이 받는 토큰을 기다리는 시간과 처음의 훅 클라이언트
// 등록 포함)과, Envoy 훅 리스너가 hook-client의 답을 기다리는 시간. hook-client가 먼저 401로 답하도록 Envoy가 더 기다린다.
const (
	HookTokenTimeout        = 5 * time.Second
	HookTokenMessageTimeout = HookTokenTimeout + time.Second
)

// HookTokenRenewBefore는 hook-client가 받아 둔 토큰을 더 쓰지 않고 새로 받는 만료 전 시간이다. 토큰 유효 시간의 절반보다 길면
// 절반이다.
const HookTokenRenewBefore = 30 * time.Second

// ConsentResponseTimeout은 Envoy가 인가 서비스의 응답을 기다리는 시간이다. 인가 서비스가 Hydra, Kratos 호출에 쓰는 시간의
// 상한(consent.RequestTimeout)보다 길다.
const ConsentResponseTimeout = 15 * time.Second

// MaxRequestBytes는 Envoy가 받는 요청 본문의 상한이다. 공개 리스너와 관리 리스너의 모든 경로에 적용한다.
// policy 서비스가 본문을 모아 받는 Envoy 버퍼 한도(연결마다 1 MiB)와 같다. 본문을 policy 서비스에 묻기 전에 다 받아 두므로,
// policy 서비스가 요청 헤더에 답하기 전에 한도를 넘는 본문이 와도 413으로 끝난다.
const MaxRequestBytes = 1 << 20

// AddressLimitAddresses는 Envoy가 클라이언트 주소마다 요청을 세는 제한에서 기억하는 주소의 최대 개수다
// (local_ratelimit의 max_dynamic_descriptors). 넘으면 가장 오래 쓰지 않은 주소의 기록을 지우고, 그 주소의 다음 요청은 새로 센다.
const AddressLimitAddresses = 10000

// IdentifierLimitNamespace와 IdentifierLimitKey는 policy 서비스가 넘기는 식별자 제출에 붙이는 동적 메타데이터의 이름공간과 키다.
// 값은 식별자별 요청 제한의 키(메서드, 제출 경로, 식별자의 해시)이고, Envoy가 policy 서비스 다음 필터에서 이 값마다 센다.
const (
	IdentifierLimitNamespace = "auth.identifier_limit"
	IdentifierLimitKey       = "key"
)

// IdentifierLimitKeys는 Envoy가 식별자별 요청 제한에서 기억하는 키의 최대 개수다(local_ratelimit의 max_dynamic_descriptors).
// 넘으면 가장 오래 쓰지 않은 키의 기록을 지우고, 그 키의 다음 요청은 새로 센다.
const IdentifierLimitKeys = 10000

// RequestTimeout은 Envoy가 요청을 다 받아 넘기기까지 기다리는 시간이다: policy 서비스의 한 메시지(MessageTimeout)에 본문을 보내는 시간의 여유를 더한다.
const RequestTimeout = 60 * time.Second

// AlivePath는 프로세스가 살아 있는지 답하는 상태 확인 경로다. Envoy는 경로가 정확히 AlivePath인 요청(쿼리 문자열은 상관없음)을
// 전달하지 않고, 주기적으로 검사한 대상(HealthCheckInterval)이 모두 정상이면 200, 하나라도 비정상이면 503으로 직접 응답한다.
// Envoy가 인가 서비스, Kratos, Hydra를 검사하는 GET 경로이기도 하다.
const AlivePath = "/health/alive"

// ReadyPath는 AlivePath가 200이고 Kratos와 Hydra가 데이터베이스까지 써서 요청을 처리할 수 있는지 답하는 상태 확인 경로다. Envoy는
// 경로가 정확히 ReadyPath인 요청(쿼리 문자열은 상관없음)을 받을 때만, AlivePath가 200인 상태이면 같은 경로로 Kratos에 묻고 Kratos가
// 200으로 답하면 Hydra로 전달한다. AlivePath가 503인 상태이면 묻지 않고 503으로 응답한다.
// Kratos와 Hydra는 이 경로에서 자기 데이터베이스 연결과 마이그레이션까지 확인해 답한다.
const ReadyPath = "/health/ready"

// DefaultReadyTimeout과 MaxReadyTimeout은 Envoy가 ReadyPath 요청에서 Kratos와 Hydra 각각의 응답을 기다리는
// 시간(HEALTH_READY_TIMEOUT)의 기본값과 상한이다. 상한은 Envoy가 요청 하나를 기다리는 RequestTimeout보다 짧다.
const (
	DefaultReadyTimeout = 5 * time.Second
	MaxReadyTimeout     = 30 * time.Second
)

// ReadyLimitBurst와 ReadyLimitInterval은 Envoy가 받는 ReadyPath 요청의 제한이다. 모든 클라이언트의 요청을 합해 ReadyLimitBurst번까지
// 연달아 받고, 쓴 횟수는 ReadyLimitInterval마다 한 번씩 다시 채운다. 넘은 요청은 Kratos와 Hydra로 보내지 않고 429로 응답한다.
const (
	ReadyLimitBurst    = 5
	ReadyLimitInterval = time.Second
)

// Envoy가 policy 서비스와 hook-client(gRPC 상태 확인 프로토콜), 인가 서비스, Kratos, Hydra(GET AlivePath), Smokescreen(TCP
// 연결)을 검사하는 간격, 응답 제한 시간, 비정상과 정상으로 바꾸는 연속 실패·성공 횟수.
const (
	HealthCheckInterval    = 2 * time.Second
	HealthCheckTimeout     = 1 * time.Second
	HealthCheckUnhealthyAt = 2
	HealthCheckHealthyAt   = 2
)
