package extproctest

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	extprocv3 "github.com/envoyproxy/go-control-plane/envoy/service/ext_proc/v3"
	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/apierror"
	"github.com/onprem-hipster-timer/auth/internal/clientid/oauthflow"
	"github.com/onprem-hipster-timer/auth/internal/extproc"
	"github.com/onprem-hipster-timer/auth/internal/ory/whoami"
	"github.com/onprem-hipster-timer/auth/internal/policy"
)

// refusal은 apierror 목록의 오류 entry를 받는 요청 하나와 그 응답이다.
type refusal struct {
	entry, name string
	send        func(t *testing.T) *extprocv3.ProcessingResponse
	want        policy.Response
}

// sendBody는 fakeCourier만 둔 Server에 path로 본문 하나를 보내는 함수다.
func sendBody(path, contentType, body string) func(t *testing.T) *extprocv3.ProcessingResponse {
	return func(t *testing.T) *extprocv3.ProcessingResponse {
		return submitBody(t, open(t, &fakeCourier{}), "POST", path, contentType, body)
	}
}

// bodyRefusals는 본문을 보고 답하는 오류다.
var bodyRefusals = []refusal{
	{"InvalidRequestBody", "깨진 JSON 로그인 제출", sendBody(loginPath, jsonType, `{"method":`), unreadableBody},
	{"InvalidMethod", "method가 없는 로그인 제출", sendBody(loginPath, jsonType, `{"identifier":"a@example.com"}`), invalidMethod},
	{"UndefinedField", "method가 정의하지 않은 필드가 있는 로그인 제출", sendBody(loginPath, jsonType, `{"method":"password","x":1}`),
		undefinedField("x")},
	{"InvalidFieldType", "password가 수인 로그인 제출", sendBody(loginPath, jsonType, `{"method":"password","password":1}`),
		invalidFieldType("password", "문자열")},
	{"InvalidIdentifier", "ASCII 밖의 식별자가 있는 복구 제출",
		sendBody("/identity/self-service/recovery?flow=a", formType, "method=code&email=m%C3%A9mber%40example.com"),
		policy.Response{Status: http.StatusBadRequest, Body: `{"error":{"id":"invalid_identifier","code":400,"status":"Bad Request",` +
			`"reason":"로그인 식별자와 이메일에는 ASCII 문자만 쓸 수 있습니다."}}`}},
	{"AddressNotAccepted", "게스트 주소의 복구 제출",
		sendBody("/identity/self-service/recovery?flow=a", jsonType, `{"method":"code","email":"x@guest.invalid"}`),
		policy.Response{Status: http.StatusBadRequest, Body: `{"error":{"id":"address_not_accepted","code":400,"status":"Bad Request",` +
			`"reason":"이 주소로는 인증·복구를 요청할 수 없습니다."}}`}},
}

// sessionRefusals는 세션, Turnstile을 보고 답하는 오류다.
var sessionRefusals = []refusal{
	{"Unavailable", "Kratos에 닿지 않을 때의 설정 제출", func(t *testing.T) *extprocv3.ProcessingResponse {
		closed := httptest.NewServer(http.NotFoundHandler())
		closed.Close()
		stream := streams(t, &extproc.Server{Courier: &fakeCourier{}, Rules: policy.Rules{Sessions: whoami.New(closed.URL)}})()
		return settingsSubmit(t, stream, "POST", settingsPath, jsonType, "st", passwordChange)
	}, policy.Response{Status: http.StatusBadGateway, Body: `{"detail":"Authentication service unavailable"}`}},
	{"SettingsRequireEmailRecovery", "비밀번호로 로그인한 세션의 비밀번호 변경", func(t *testing.T) *extprocv3.ProcessingResponse {
		kratos := &fakeWhoami{sessions: map[string]string{"st": passwordSession}}
		return settingsSubmit(t, newSettingsServer(t, kratos)(), "POST", settingsPath, jsonType, "st", passwordChange)
	}, policy.Response{Status: http.StatusForbidden, Body: `{"error":{"id":"settings_require_email_recovery","code":403,"status":"Forbidden",` +
		`"reason":"비밀번호는 메일로 받은 코드로 본인 확인을 마친 뒤에만 바꿀 수 있습니다."}}`}},
	{"GuestHandleImmutable", "게스트 세션의 다른 handle로 바꾸는 profile 변경", func(t *testing.T) *extprocv3.ProcessingResponse {
		kratos := &fakeWhoami{sessions: map[string]string{"st": guestSession}}
		return sessionSubmit(t, newGuestSettingsStreams(t, kratos, &siteverify{}, "guest"), jsonType,
			`{"method":"profile","traits":{"handle":"other@guest.invalid","name":"철수"}}`, "x-turnstile-token", "t")
	}, policy.Response{Status: http.StatusForbidden, Body: `{"error":{"id":"guest_handle_immutable","code":403,"status":"Forbidden",` +
		`"reason":"게스트 계정의 handle은 변경할 수 없습니다."}}`}},
	{"GuestVerificationFailed", "X-Turnstile-Token이 없는 게스트 handle 로그인", func(t *testing.T) *extprocv3.ProcessingResponse {
		return submitWith(t, newGuestStreams(t, &siteverify{})(), "POST", loginPath, jsonType, guestPassword(guestHandle))
	}, policy.Response{Status: http.StatusForbidden, Body: `{"error":{"id":"guest_verification_failed","code":403,"status":"Forbidden",` +
		`"reason":"확인을 통과하지 못했습니다. 다시 시도하세요."}}`}},
	{"GuestVerificationUnavailable", "siteverify가 500으로 답할 때의 게스트 handle 로그인", func(t *testing.T) *extprocv3.ProcessingResponse {
		return submitWith(t, newGuestStreams(t, &siteverify{status: 500})(), "POST", loginPath, jsonType, guestPassword(guestHandle),
			"x-turnstile-token", "t")
	}, policy.Response{Status: http.StatusServiceUnavailable, Body: `{"error":{"id":"guest_verification_unavailable","code":503,` +
		`"status":"Service Unavailable","reason":"확인 서비스에 연결할 수 없습니다."}}`}},
}

// clientIDRefusals는 client_id 주소의 문서를 보고 답하는 오류다.
var clientIDRefusals = []refusal{
	{"ClientMetadataRefused", "ClientIDs가 받지 않는 인가 요청", func(t *testing.T) *extprocv3.ProcessingResponse {
		return exchange(t, clientIDStream(t, &fakeClientIDs{err: &oauthflow.Error{}}), requestHeaders("GET", urlClientAuth, "", true))
	}, policy.Response{Status: http.StatusBadRequest, Body: `{"error":{"id":"invalid_client","code":400,"status":"Bad Request",` +
		`"reason":"클라이언트를 확인할 수 없습니다."}}`}},
}

func TestProcessRefusals(t *testing.T) {
	refusals := slices.Concat(bodyRefusals, sessionRefusals, clientIDRefusals)
	for _, r := range refusals {
		t.Run(r.name+"은 "+r.entry+"의 상태와 본문으로 답한다", func(t *testing.T) {
			immediate := r.send(t).GetImmediateResponse()
			require.Equal(t, r.want.Status, int(immediate.GetStatus().GetCode()), "응답 %v", immediate)
			require.Equal(t, r.want.Body, string(immediate.GetBody()))
		})
	}
	t.Run("policy 서비스가 답하는 apierror 목록의 오류마다 그 오류를 받는 요청이 있다", func(t *testing.T) {
		var entries []string
		for _, r := range refusals {
			entries = append(entries, r.entry)
		}
		require.ElementsMatch(t, apierror.Policy, entries)
	})
}
