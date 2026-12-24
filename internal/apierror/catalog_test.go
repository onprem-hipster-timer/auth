package apierror_test

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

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
		{"VerificationFailed", apierror.VerificationFailed.Response(), apierror.Response{http.StatusForbidden,
			`{"error":{"id":"verification_failed","code":403,"status":"Forbidden",` +
				`"reason":"확인을 통과하지 못했습니다. 다시 시도하세요."}}`}},
		{"VerificationUnavailable", apierror.VerificationUnavailable.Response(), apierror.Response{
			http.StatusServiceUnavailable, `{"error":{"id":"verification_unavailable","code":503,` +
				`"status":"Service Unavailable","reason":"확인 서비스에 연결할 수 없습니다."}}`}},
		{"ConsentForbidden", apierror.ConsentForbidden.Response(), apierror.Response{http.StatusForbidden,
			`{"error":{"id":"consent_forbidden","code":403,"status":"Forbidden",` +
				`"reason":"이 세션으로는 인가 요청을 처리할 수 없습니다."}}`}},
		{"IdentityNotFound", apierror.IdentityNotFound.Response(), apierror.Response{http.StatusForbidden,
			`{"error":{"id":"identity_not_found","code":403,"status":"Forbidden",` +
				`"reason":"토큰의 subject인 identity가 없습니다."}}`}},
		{"IdentityInactive", apierror.IdentityInactive.Response(), apierror.Response{http.StatusForbidden,
			`{"error":{"id":"identity_inactive","code":403,"status":"Forbidden",` +
				`"reason":"토큰의 subject인 identity가 비활성 상태입니다."}}`}},
		{"InvalidConsentChallenge 400", apierror.InvalidConsentChallenge(http.StatusBadRequest).Response(), apierror.Response{
			http.StatusBadRequest, `{"error":{"id":"invalid_consent_challenge","code":400,"status":"Bad Request",` +
				`"reason":"인가 요청을 찾을 수 없습니다."}}`}},
		{"InvalidConsentChallenge 404", apierror.InvalidConsentChallenge(http.StatusNotFound).Response(), apierror.Response{
			http.StatusNotFound, `{"error":{"id":"invalid_consent_challenge","code":404,"status":"Not Found",` +
				`"reason":"인가 요청을 찾을 수 없습니다."}}`}},
		{"InvalidConsentChallenge 410", apierror.InvalidConsentChallenge(http.StatusGone).Response(), apierror.Response{
			http.StatusGone, `{"error":{"id":"invalid_consent_challenge","code":410,"status":"Gone",` +
				`"reason":"인가 요청을 찾을 수 없습니다."}}`}},
	}
	for _, tt := range tests {
		t.Run(tt.name+"의 상태와 본문은 정해 둔 값 그대로다", func(t *testing.T) {
			assert.Equal(t, tt.want, tt.got)
		})
	}
}

func TestLogoutCatalog(t *testing.T) {
	tests := []struct {
		name      string
		got, want apierror.Response
	}{
		{"IDTokenHintRequired", apierror.IDTokenHintRequired.Response(), apierror.Response{http.StatusBadRequest,
			`{"error":{"id":"id_token_hint_required","code":400,"status":"Bad Request","reason":"로그아웃 요청에 id_token_hint가 필요합니다."}}`}},
		{"LogoutNotAllowed", apierror.LogoutNotAllowed.Response(), apierror.Response{http.StatusForbidden,
			`{"error":{"id":"logout_not_allowed","code":403,"status":"Forbidden","reason":"이 클라이언트는 로그아웃을 시작할 수 없습니다."}}`}},
		{"InvalidLogoutChallenge 400", apierror.InvalidLogoutChallenge(http.StatusBadRequest).Response(), apierror.Response{
			http.StatusBadRequest, `{"error":{"id":"invalid_logout_challenge","code":400,"status":"Bad Request",` +
				`"reason":"로그아웃 요청을 찾을 수 없습니다."}}`}},
		{"InvalidLogoutChallenge 410", apierror.InvalidLogoutChallenge(http.StatusGone).Response(), apierror.Response{
			http.StatusGone, `{"error":{"id":"invalid_logout_challenge","code":410,"status":"Gone",` +
				`"reason":"로그아웃 요청을 찾을 수 없습니다."}}`}},
	}
	for _, tt := range tests {
		t.Run(tt.name+"의 상태와 본문은 정해 둔 값 그대로다", func(t *testing.T) {
			assert.Equal(t, tt.want, tt.got)
		})
	}
}

func TestSubmissionCatalog(t *testing.T) {
	tests := []struct {
		name string
		got  apierror.Response
		want apierror.Response
	}{
		{"InvalidMethod", apierror.InvalidMethod.Response(), apierror.Response{http.StatusBadRequest,
			`{"error":{"id":"invalid_method","code":400,"status":"Bad Request",` +
				`"reason":"method가 없거나 이 요청에 쓸 수 없는 값입니다."}}`}},
		{"UndefinedField", apierror.UndefinedField("x").Response(), undefinedField(`x`)},
		{"큰따옴표가 있는 이름의 UndefinedField", apierror.UndefinedField(`a"b`).Response(), undefinedField(`a\"b`)},
		{"역슬래시가 있는 이름의 UndefinedField", apierror.UndefinedField(`a\b`).Response(), undefinedField(`a\\b`)},
		{"줄바꿈이 있는 이름의 UndefinedField", apierror.UndefinedField("x\n1").Response(), undefinedField(`x\n1`)},
		{"한국어 이름의 UndefinedField", apierror.UndefinedField("이름").Response(), undefinedField(`이름`)},
		{"64바이트인 이름의 UndefinedField", apierror.UndefinedField(strings.Repeat("a", 61) + "가").Response(),
			undefinedField(strings.Repeat("a", 61) + "가")},
		{"64바이트 경계에 걸친 문자가 있는 이름의 UndefinedField", apierror.UndefinedField(strings.Repeat("a", 62) + "가").Response(),
			undefinedField(strings.Repeat("a", 62))},
		{"64바이트를 넘는 ASCII 이름의 UndefinedField", apierror.UndefinedField(strings.Repeat("a", 100)).Response(),
			undefinedField(strings.Repeat("a", 64))},
		{"UTF-8이 아닌 바이트가 있는 이름의 UndefinedField", apierror.UndefinedField("a\xffb").Response(), undefinedField("a\uFFFDb")},
		{"UndefinedField 문서용", apierror.UndefinedFieldTemplate(), undefinedField(`<필드 이름>`)},
		{"문자열 필드의 InvalidFieldType", apierror.InvalidFieldType("password", "문자열").Response(),
			invalidFieldType(`password(문자열)`)},
		{"불리언 필드의 InvalidFieldType", apierror.InvalidFieldType("resend", "불리언").Response(), invalidFieldType(`resend(불리언)`)},
		{"객체 필드의 InvalidFieldType", apierror.InvalidFieldType("traits", "객체").Response(), invalidFieldType(`traits(객체)`)},
		{"64바이트 경계에 걸친 문자가 있는 이름의 InvalidFieldType", apierror.InvalidFieldType(strings.Repeat("a", 63)+"가", "문자열").Response(),
			invalidFieldType(strings.Repeat("a", 63) + "(문자열)")},
		{"InvalidFieldType 문서용", apierror.InvalidFieldTypeTemplate(), invalidFieldType(`<필드 이름>(<형식>)`)},
	}
	for _, tt := range tests {
		t.Run(tt.name+"의 상태와 본문은 정해 둔 값 그대로다", func(t *testing.T) {
			assert.Equal(t, tt.want, tt.got)
		})
	}
}

// undefinedField는 reason이 "method가 받지 않는 필드입니다: "에 name(JSON 문자열 안의 표기)을 이은 400 undefined_field다.
func undefinedField(name string) apierror.Response {
	return apierror.Response{http.StatusBadRequest, `{"error":{"id":"undefined_field","code":400,"status":"Bad Request",` +
		`"reason":"method가 받지 않는 필드입니다: ` + name + `"}}`}
}

// invalidFieldType은 reason이 "필드의 값 형식이 맞지 않습니다: "에 field(JSON 문자열 안의 표기)를 이은 400 invalid_field_type이다.
func invalidFieldType(field string) apierror.Response {
	return apierror.Response{http.StatusBadRequest, `{"error":{"id":"invalid_field_type","code":400,"status":"Bad Request",` +
		`"reason":"필드의 값 형식이 맞지 않습니다: ` + field + `"}}`}
}

func TestFormat(t *testing.T) {
	t.Run("한국어와 HTML 특수 문자는 이스케이프하지 않고 그대로 적는다", func(t *testing.T) {
		got := apierror.Error{"x", http.StatusBadRequest, `가·<&>"`}.Response().Body
		assert.Equal(t, `{"error":{"id":"x","code":400,"status":"Bad Request","reason":"가·<&>\""}}`, got)
	})
	t.Run("감싼 오류에서 꺼낸 Error는 감싸기 전과 같은 상태와 본문이다", func(t *testing.T) {
		var got apierror.Error
		require.ErrorAs(t, fmt.Errorf("인가 요청: %w", apierror.InvalidConsentChallenge(http.StatusGone)), &got)
		assert.Equal(t, apierror.InvalidConsentChallenge(http.StatusGone).Response(), got.Response())
	})
}

// catalogNames는 catalog.go의 오류 이름이다. 형식(Error, Detail, RetryDetail)의 값인 변수와 Error를 돌려주는 함수다.
func catalogNames(t *testing.T) []string {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), "catalog.go", nil, 0)
	require.NoError(t, err)
	formats := map[string]bool{"Error": true, "Detail": true, "RetryDetail": true}
	var names []string
	for _, decl := range file.Decls {
		switch d := decl.(type) {
		case *ast.GenDecl:
			for _, spec := range d.Specs {
				value, ok := spec.(*ast.ValueSpec)
				if !ok {
					continue
				}
				for i, name := range value.Names {
					lit, ok := value.Values[i].(*ast.CompositeLit)
					if ok && name.IsExported() && formats[typeName(lit.Type)] {
						names = append(names, name.Name)
					}
				}
			}
		case *ast.FuncDecl:
			results := d.Type.Results
			if d.Name.IsExported() && results != nil && len(results.List) == 1 && typeName(results.List[0].Type) == "Error" {
				names = append(names, d.Name.Name)
			}
		}
	}
	return names
}

func typeName(expr ast.Expr) string {
	ident, ok := expr.(*ast.Ident)
	if !ok {
		return ""
	}
	return ident.Name
}

func TestServiceLists(t *testing.T) {
	t.Run("서비스마다 답하는 오류 이름을 합치면 목록의 오류 전체다", func(t *testing.T) {
		union := slices.Compact(slices.Sorted(slices.Values(slices.Concat(apierror.Policy, apierror.Envoy, apierror.Consent))))
		names := catalogNames(t)
		assert.Equal(t, slices.Sorted(slices.Values(names)), union)
	})
	t.Run("서비스마다 답하는 오류 이름은 한 번씩만 적는다", func(t *testing.T) {
		for _, list := range [][]string{apierror.Policy, apierror.Envoy, apierror.Consent} {
			assert.Len(t, slices.Compact(slices.Sorted(slices.Values(list))), len(list), "%v", list)
		}
	})
}
