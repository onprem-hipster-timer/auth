package envvar

// ConsentUIURL은 인가 서비스(cmd/policy consent)가 읽는 환경 변수다.
var ConsentUIURL = Var{
	Name: "CONSENT_UI_URL",
	Effect: "인가 화면이 필요한 클라이언트의 인가 요청에서 브라우저를 보낼 인가 화면 주소(http 또는 https). 인가 서비스가 " +
		"쿼리 문자열에 `consent_challenge`를 추가해 이 주소로 303 응답한다. 설정하지 않으면 그런 인가 요청을 `access_denied`로 거부한다. " +
		"`client_id`가 https 주소인 클라이언트의 로그아웃 요청에서는 `logout_challenge`를 추가해 303 응답하고, 설정하지 않으면 403으로 거부한다. " +
		"`skip_consent` 클라이언트의 인가 요청에는 사용하지 않는다. http, https 주소가 아니면 실행되지 않는다",
}

// SecondFactorExemptIdentities는 client_id가 https 주소인 클라이언트의 인가에 2단계 인증을 요구하지 않는 identity다.
var SecondFactorExemptIdentities = Var{
	Name: "SECOND_FACTOR_EXEMPT_IDENTITIES",
	Effect: "`client_id`가 https 주소인 클라이언트의 인가에 2단계 인증을 요구하지 않는 회원의 Kratos identity id(UUID, 쉼표로 구분). " +
		"항목의 앞뒤 공백과 대소문자는 구분하지 않는다. 게스트의 id를 적어도 게스트의 인가 요청은 거부한다. 로그인과 설정 변경에는 " +
		"영향이 없다. 비워 두면 모든 회원에게 2단계 인증을 요구한다. UUID가 아닌 항목이나 빈 항목이 있으면 실행되지 않는다",
}

// Consent는 인가 서비스가 읽는 환경 변수 전부다.
var Consent = []Var{
	ConsentUIURL, SecondFactorExemptIdentities, ClientIDMetadataTrustedClients, ClientIDMetadataReadScope,
	ClientIDMetadataWriteScope, ClientIDMetadataOptInScopes, ClientIDMetadataResources,
}
