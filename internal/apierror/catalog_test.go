package apierror_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/onprem-hipster-timer/auth/internal/apierror"
)

func TestCatalog(t *testing.T) {
	tests := []struct {
		name string
		got  apierror.Response
		want apierror.Response
	}{
		{"InvalidRequestBody", apierror.InvalidRequestBody.Response(), apierror.Response{http.StatusBadRequest,
			`{"error":{"id":"invalid_request_body","code":400,"status":"Bad Request",` +
				`"reason":"요청 본문을 읽을 수 없습니다."}}`}},
		{"Unavailable", apierror.Unavailable.Response(), apierror.Response{http.StatusBadGateway,
			`{"detail":"Authentication service unavailable"}`}},
		{"RateLimited 1초", apierror.RateLimited.Response(1), apierror.Response{http.StatusTooManyRequests,
			`{"detail":"요청 한도를 초과했습니다. 잠시 후 다시 시도해주세요.","retry_after":1}`}},
		{"RateLimited 60초", apierror.RateLimited.Response(60), apierror.Response{http.StatusTooManyRequests,
			`{"detail":"요청 한도를 초과했습니다. 잠시 후 다시 시도해주세요.","retry_after":60}`}},
		{"RateLimited 문서용", apierror.RateLimited.Template(), apierror.Response{http.StatusTooManyRequests,
			`{"detail":"요청 한도를 초과했습니다. 잠시 후 다시 시도해주세요.","retry_after":%d}`}},
		{"InvalidIdentifier", apierror.InvalidIdentifier.Response(), apierror.Response{http.StatusBadRequest,
			`{"error":{"id":"invalid_identifier","code":400,"status":"Bad Request",` +
				`"reason":"로그인 식별자와 이메일에는 ASCII 문자만 쓸 수 있습니다."}}`}},
		{"AddressNotAccepted", apierror.AddressNotAccepted.Response(), apierror.Response{http.StatusBadRequest,
			`{"error":{"id":"address_not_accepted","code":400,"status":"Bad Request",` +
				`"reason":"이 주소로는 인증·복구를 요청할 수 없습니다."}}`}},
		{"SettingsRequireEmailRecovery", apierror.SettingsRequireEmailRecovery.Response(), apierror.Response{http.StatusForbidden,
			`{"error":{"id":"settings_require_email_recovery","code":403,"status":"Forbidden",` +
				`"reason":"비밀번호는 메일로 받은 코드로 본인 확인을 마친 뒤에만 바꿀 수 있습니다."}}`}},
		{"GuestHandleImmutable", apierror.GuestHandleImmutable.Response(), apierror.Response{http.StatusForbidden,
			`{"error":{"id":"guest_handle_immutable","code":403,"status":"Forbidden",` +
				`"reason":"게스트 계정의 handle은 변경할 수 없습니다."}}`}},
		{"GuestVerificationFailed", apierror.GuestVerificationFailed.Response(), apierror.Response{http.StatusForbidden,
			`{"error":{"id":"guest_verification_failed","code":403,"status":"Forbidden",` +
				`"reason":"확인을 통과하지 못했습니다. 다시 시도하세요."}}`}},
		{"GuestVerificationUnavailable", apierror.GuestVerificationUnavailable.Response(), apierror.Response{
			http.StatusServiceUnavailable, `{"error":{"id":"guest_verification_unavailable","code":503,` +
				`"status":"Service Unavailable","reason":"확인 서비스에 연결할 수 없습니다."}}`}},
		{"ConsentForbidden", apierror.ConsentForbidden.Response(), apierror.Response{http.StatusForbidden,
			`{"error":{"id":"consent_forbidden","code":403,"status":"Forbidden",` +
				`"reason":"이 세션으로는 승인 요청을 처리할 수 없습니다."}}`}},
		{"IdentityNotFound", apierror.IdentityNotFound.Response(), apierror.Response{http.StatusForbidden,
			`{"error":{"id":"identity_not_found","code":403,"status":"Forbidden",` +
				`"reason":"토큰의 subject인 identity가 없습니다."}}`}},
		{"IdentityInactive", apierror.IdentityInactive.Response(), apierror.Response{http.StatusForbidden,
			`{"error":{"id":"identity_inactive","code":403,"status":"Forbidden",` +
				`"reason":"토큰의 subject인 identity가 비활성 상태입니다."}}`}},
		{"InvalidConsentChallenge 400", apierror.InvalidConsentChallenge(http.StatusBadRequest).Response(), apierror.Response{
			http.StatusBadRequest, `{"error":{"id":"invalid_consent_challenge","code":400,"status":"Bad Request",` +
				`"reason":"승인 요청을 찾을 수 없습니다."}}`}},
		{"InvalidConsentChallenge 404", apierror.InvalidConsentChallenge(http.StatusNotFound).Response(), apierror.Response{
			http.StatusNotFound, `{"error":{"id":"invalid_consent_challenge","code":404,"status":"Not Found",` +
				`"reason":"승인 요청을 찾을 수 없습니다."}}`}},
		{"InvalidConsentChallenge 410", apierror.InvalidConsentChallenge(http.StatusGone).Response(), apierror.Response{
			http.StatusGone, `{"error":{"id":"invalid_consent_challenge","code":410,"status":"Gone",` +
				`"reason":"승인 요청을 찾을 수 없습니다."}}`}},
	}
	for _, tt := range tests {
		t.Run(tt.name+"의 상태와 본문은 정해 둔 값 그대로다", func(t *testing.T) {
			assert.Equal(t, tt.want, tt.got)
		})
	}
}

func TestFormat(t *testing.T) {
	t.Run("한국어와 HTML 특수 문자는 이스케이프하지 않고 그대로 적는다", func(t *testing.T) {
		got := apierror.Error{"x", http.StatusBadRequest, `가·<&>"`}.Response().Body
		assert.Equal(t, `{"error":{"id":"x","code":400,"status":"Bad Request","reason":"가·<&>\""}}`, got)
	})
}
