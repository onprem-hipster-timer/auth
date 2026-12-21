package apierror

import "net/http"

// policy 서비스와 인가 서비스가 답하는 오류.
var (
	// InvalidRequestBody는 읽을 수 없거나 받지 않는 요청 본문이다.
	InvalidRequestBody = Error{"invalid_request_body", http.StatusBadRequest, "요청 본문을 읽을 수 없습니다."}
	// Unavailable은 Kratos, Hydra를 쓸 수 없을 때다.
	Unavailable = Detail{http.StatusBadGateway, "Authentication service unavailable"}
)

// Envoy가 요청 제한으로 답하는 오류. retry_after는 Envoy가 붙인 Retry-After 값이다.
var RateLimited = RetryDetail{http.StatusTooManyRequests, "요청 한도를 초과했습니다. 잠시 후 다시 시도해주세요."}

// policy 서비스가 답하는 오류.
var (
	// InvalidIdentifier는 ASCII가 아닌 문자가 있는 식별자다.
	InvalidIdentifier = Error{"invalid_identifier", http.StatusBadRequest,
		"로그인 식별자와 이메일에는 ASCII 문자만 쓸 수 있습니다."}
	// InvalidMethod는 method가 없거나, 문자열이 아니거나, 그 제출 경로에 정의되지 않은 값인 제출이다.
	InvalidMethod = Error{"invalid_method", http.StatusBadRequest, "method가 없거나 이 요청에 쓸 수 없는 값입니다."}
	// AddressNotAccepted는 게스트 주소로 한 이메일 인증, 계정 복구다.
	AddressNotAccepted = Error{"address_not_accepted", http.StatusBadRequest, "이 주소로는 인증·복구를 요청할 수 없습니다."}
	// SettingsRequireEmailRecovery는 복구 코드로 만든 세션이 아닌 세션의 비밀번호 변경이다.
	SettingsRequireEmailRecovery = Error{"settings_require_email_recovery", http.StatusForbidden,
		"비밀번호는 메일로 받은 코드로 본인 확인을 마친 뒤에만 바꿀 수 있습니다."}
	// GuestHandleImmutable은 게스트 세션의 handle 변경이다.
	GuestHandleImmutable = Error{"guest_handle_immutable", http.StatusForbidden, "게스트 계정의 handle은 변경할 수 없습니다."}
	// VerificationFailed는 통과하지 못한 Turnstile 확인이다.
	VerificationFailed = Error{"verification_failed", http.StatusForbidden, "확인을 통과하지 못했습니다. 다시 시도하세요."}
	// VerificationUnavailable은 Turnstile에 연결할 수 없거나 응답을 해석할 수 없을 때다.
	VerificationUnavailable = Error{"verification_unavailable", http.StatusServiceUnavailable,
		"확인 서비스에 연결할 수 없습니다."}
)

// ClientMetadataRefused는 status로 답하는, client_id 주소의 문서로 확인하지 못한 인가 요청이다. 까닭과 상관없이 같은 문구로
// 답하고, 다시 시도하면 확인할 수도 있는 실패는 503, 그 밖에는 400이다.
func ClientMetadataRefused(status int) Error {
	return Error{"invalid_client", status, "클라이언트를 확인할 수 없습니다."}
}

// UndefinedField는 method가 받지 않는 필드 name이 있는 제출이다. name은 FieldName으로 적는다.
func UndefinedField(name string) Error {
	return Error{"undefined_field", http.StatusBadRequest, "method가 받지 않는 필드입니다: " + FieldName(name)}
}

// InvalidFieldType은 값의 형식이 want(문자열, 불리언, 객체)가 아닌 필드 name이 있는 제출이다. name은 FieldName으로 적는다.
func InvalidFieldType(name, want string) Error {
	return Error{"invalid_field_type", http.StatusBadRequest, "필드의 값 형식이 맞지 않습니다: " + FieldName(name) + "(" + want + ")"}
}

// UndefinedFieldTemplate은 필드 이름 자리에 <필드 이름>을 둔 UndefinedField의 상태와 본문이다. 문서의 응답 표가 쓴다.
func UndefinedFieldTemplate() Response {
	return UndefinedField("<필드 이름>").Response()
}

// InvalidFieldTypeTemplate은 필드 이름과 형식 자리에 <필드 이름>, <형식>을 둔 InvalidFieldType의 상태와 본문이다. 문서의
// 응답 표가 쓴다.
func InvalidFieldTypeTemplate() Response {
	return InvalidFieldType("<필드 이름>", "<형식>").Response()
}

// 인가 서비스가 답하는 오류.
var (
	// ConsentForbidden은 인가 요청의 subject가 아닌 세션이다.
	ConsentForbidden = Error{"consent_forbidden", http.StatusForbidden, "이 세션으로는 인가 요청을 처리할 수 없습니다."}
	// IdentityNotFound는 토큰을 갱신할 subject identity가 없을 때다.
	IdentityNotFound = Error{"identity_not_found", http.StatusForbidden, "토큰의 subject인 identity가 없습니다."}
	// IdentityInactive는 토큰을 갱신할 subject identity가 비활성일 때다.
	IdentityInactive = Error{"identity_inactive", http.StatusForbidden, "토큰의 subject인 identity가 비활성 상태입니다."}
	// SecondFactorRequired는 client_id가 https 주소인 클라이언트의 인가에 2단계 인증을 거치지 않은 회원의 세션이다.
	SecondFactorRequired = Error{"second_factor_required", http.StatusForbidden, "2단계 인증을 마친 뒤 다시 시도하세요."}
	// IDTokenHintRequired는 id_token_hint 없이 시작한 로그아웃 요청이다.
	IDTokenHintRequired = Error{"id_token_hint_required", http.StatusBadRequest, "로그아웃 요청에 id_token_hint가 필요합니다."}
)

// InvalidConsentChallenge는 status로 답하는, 찾을 수 없는 인가 요청이다.
func InvalidConsentChallenge(status int) Error {
	return Error{"invalid_consent_challenge", status, "인가 요청을 찾을 수 없습니다."}
}

// InvalidLogoutChallenge는 status로 답하는, 찾을 수 없는 로그아웃 요청이다.
func InvalidLogoutChallenge(status int) Error {
	return Error{"invalid_logout_challenge", status, "로그아웃 요청을 찾을 수 없습니다."}
}

// NotReady는 인가 서비스가 상태 확인(layout.ReadyPath)에서 준비되지 않은 대상이 있을 때 답하는 오류다. 대상마다 이유는
// Target으로 시작하는 문구 중 하나다.
var NotReady = TargetErrors{http.StatusServiceUnavailable}

// NotReady가 대상마다 적는 이유. 대상의 주소와 받은 오류는 적지 않는다.
const (
	// TargetUnreachable은 연결할 수 없거나 연결이 끊긴 대상이다.
	TargetUnreachable = "연결할 수 없습니다."
	// TargetNotReady는 준비되지 않았다고 답한 대상이다(HTTP 200이 아닌 응답, gRPC SERVING이 아닌 상태).
	TargetNotReady = "준비되지 않았습니다."
	// TargetTimedOut은 정해 둔 시간(HEALTH_READY_TIMEOUT) 안에 답하지 않은 대상이다.
	TargetTimedOut = "제한 시간 안에 답하지 않았습니다."
)

// 서비스마다 답하는 오류의 이름(이 파일의 변수, 함수 이름). 세 목록을 합치면 이 파일의 오류 전체다(catalog_test.go).
// policy 서비스와 인가 서비스의 테스트는 목록의 이름마다 그 오류를 받는 요청을 하나씩 보낸다(internal/extproc/extproctest/refusals_test.go,
// internal/consent/handler_refusals_test.go). Envoy의 오류는 internal/config/envoyconfig가 설정에 넣는다.
var (
	Policy = []string{
		"InvalidRequestBody", "Unavailable", "InvalidIdentifier", "InvalidMethod", "UndefinedField",
		"InvalidFieldType", "AddressNotAccepted", "SettingsRequireEmailRecovery", "GuestHandleImmutable",
		"VerificationFailed", "VerificationUnavailable", "ClientMetadataRefused",
	}
	Envoy   = []string{"RateLimited"}
	Consent = []string{
		"InvalidRequestBody", "Unavailable", "ConsentForbidden", "IdentityNotFound", "IdentityInactive",
		"InvalidConsentChallenge", "InvalidLogoutChallenge", "IDTokenHintRequired", "SecondFactorRequired", "NotReady",
	}
)
