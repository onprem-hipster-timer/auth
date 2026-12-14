package submission

import (
	"encoding/json/jsontext"
	"reflect"
	"slices"
	"strings"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
	"github.com/onprem-hipster-timer/auth/internal/ory/kratosapi"
)

// Kratos 셀프서비스 제출의 method 값. MethodOIDC, MethodPassword, MethodProfile은 검사 규칙이 method를 가릴 때 쓴다.
const (
	methodCode            = "code"
	methodIdentifierFirst = "identifier_first"
	methodLink            = "link"
	methodLookupSecret    = "lookup_secret"
	MethodOIDC            = "oidc"
	methodPasskey         = "passkey"
	MethodPassword        = "password"
	MethodProfile         = "profile"
	methodSAML            = "saml"
	methodTOTP            = "totp"
	methodWebAuthn        = "webauthn"
)

// SecondFactorMethod는 method가 2단계 인증(totp, lookup_secret)의 method인지 답한다.
func SecondFactorMethod(method string) bool {
	return method == methodTOTP || method == methodLookupSecret
}

// submitBodyTypes는 제출 경로마다 method 값과 그 method의 제출 본문 타입(internal/ory/kratosapi)이다. Kratos 명세의
// update<플로우>FlowBody가 method로 고르는 스키마와 같다(methods_internal_test.go가 api.json과 비교한다).
var submitBodyTypes = map[string]map[string]reflect.Type{
	layout.LoginSubmitPath: {
		methodCode:            reflect.TypeFor[kratosapi.UpdateLoginFlowWithCodeMethod](),
		methodIdentifierFirst: reflect.TypeFor[kratosapi.UpdateLoginFlowWithIdentifierFirstMethod](),
		methodLookupSecret:    reflect.TypeFor[kratosapi.UpdateLoginFlowWithLookupSecretMethod](),
		MethodOIDC:            reflect.TypeFor[kratosapi.UpdateLoginFlowWithOidcMethod](),
		methodPasskey:         reflect.TypeFor[kratosapi.UpdateLoginFlowWithPasskeyMethod](),
		MethodPassword:        reflect.TypeFor[kratosapi.UpdateLoginFlowWithPasswordMethod](),
		methodSAML:            reflect.TypeFor[kratosapi.UpdateLoginFlowWithSamlMethod](),
		methodTOTP:            reflect.TypeFor[kratosapi.UpdateLoginFlowWithTotpMethod](),
		methodWebAuthn:        reflect.TypeFor[kratosapi.UpdateLoginFlowWithWebAuthnMethod](),
	},
	layout.RegistrationSubmitPath: {
		methodCode:     reflect.TypeFor[kratosapi.UpdateRegistrationFlowWithCodeMethod](),
		MethodOIDC:     reflect.TypeFor[kratosapi.UpdateRegistrationFlowWithOidcMethod](),
		methodPasskey:  reflect.TypeFor[kratosapi.UpdateRegistrationFlowWithPasskeyMethod](),
		MethodPassword: reflect.TypeFor[kratosapi.UpdateRegistrationFlowWithPasswordMethod](),
		MethodProfile:  reflect.TypeFor[kratosapi.UpdateRegistrationFlowWithProfileMethod](),
		methodSAML:     reflect.TypeFor[kratosapi.UpdateRegistrationFlowWithSamlMethod](),
		methodWebAuthn: reflect.TypeFor[kratosapi.UpdateRegistrationFlowWithWebAuthnMethod](),
	},
	layout.SettingsSubmitPath: {
		methodLookupSecret: reflect.TypeFor[kratosapi.UpdateSettingsFlowWithLookupMethod](),
		MethodOIDC:         reflect.TypeFor[kratosapi.UpdateSettingsFlowWithOidcMethod](),
		methodPasskey:      reflect.TypeFor[kratosapi.UpdateSettingsFlowWithPasskeyMethod](),
		MethodPassword:     reflect.TypeFor[kratosapi.UpdateSettingsFlowWithPasswordMethod](),
		MethodProfile:      reflect.TypeFor[kratosapi.UpdateSettingsFlowWithProfileMethod](),
		methodSAML:         reflect.TypeFor[kratosapi.UpdateSettingsFlowWithSamlMethod](),
		methodTOTP:         reflect.TypeFor[kratosapi.UpdateSettingsFlowWithTotpMethod](),
		methodWebAuthn:     reflect.TypeFor[kratosapi.UpdateSettingsFlowWithWebAuthnMethod](),
	},
	layout.VerificationSubmitPath: {
		methodCode: reflect.TypeFor[kratosapi.UpdateVerificationFlowWithCodeMethod](),
		methodLink: reflect.TypeFor[kratosapi.UpdateVerificationFlowWithLinkMethod](),
	},
	layout.RecoverySubmitPath: {
		methodCode: reflect.TypeFor[kratosapi.UpdateRecoveryFlowWithCodeMethod](),
		methodLink: reflect.TypeFor[kratosapi.UpdateRecoveryFlowWithLinkMethod](),
	},
}

// refusedFields는 제출 경로와 method마다 제출 본문 타입에는 있지만 받지 않는 필드다. 본문에 있으면 정의되지 않은 필드로 본다.
var refusedFields = map[string]map[string][]string{
	layout.RecoverySubmitPath: {
		// 복구할 주소를 고르고 확인하는 단계의 필드. 회원 schema의 복구 주소는 하나이고 게스트 schema에는 없다
		methodCode: {"recovery_address", "recovery_confirm_address", "recovery_select_address", "screen"},
	},
}

// submitBody는 제출 본문 타입 하나와 그 타입이 받는 최상위 필드다.
type submitBody struct {
	typ reflect.Type
	// fields는 필드 이름(json 태그) → 구조체 필드 번호다
	fields map[string]int
	// objects는 받은 내용을 그대로 넘기는 객체 필드(jsontext.Value 필드: traits, transient_payload 등)다
	objects map[string]bool
	// refused는 타입에는 있지만 받지 않는 필드다(refusedFields)
	refused []string
}

// submitBodies는 submitBodyTypes의 타입마다 받는 필드다.
var submitBodies = func() map[string]map[string]*submitBody {
	out := map[string]map[string]*submitBody{}
	for path, methods := range submitBodyTypes {
		out[path] = map[string]*submitBody{}
		for method, t := range methods {
			out[path][method] = newSubmitBody(t, refusedFields[path][method])
		}
	}
	return out
}()

// newSubmitBody는 제출 본문 타입 t의 json 태그 가운데 refused에 없는 것으로 받는 필드를 만든다.
func newSubmitBody(t reflect.Type, refused []string) *submitBody {
	body := &submitBody{typ: t, fields: map[string]int{}, objects: map[string]bool{}, refused: refused}
	for i := range t.NumField() {
		f := t.Field(i)
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		if slices.Contains(refused, name) {
			continue
		}
		body.fields[name] = i
		if f.Type == reflect.TypeFor[*jsontext.Value]() {
			body.objects[name] = true
		}
	}
	return body
}

// field는 name과 대소문자 구분 없이(strings.EqualFold) 같은 필드 이름이다. 없으면 ok가 false다.
func (b *submitBody) field(name string) (canonical string, ok bool) {
	for f := range b.fields {
		if strings.EqualFold(f, name) {
			return f, true
		}
	}
	return "", false
}

// refuses는 name이 대소문자 구분 없이(strings.EqualFold) 받지 않는 필드인지 답한다.
func (b *submitBody) refuses(name string) bool {
	return slices.ContainsFunc(b.refused, func(f string) bool { return strings.EqualFold(f, name) })
}

// want는 필드 name이 받는 JSON 형식이다.
func (b *submitBody) want(name string) string {
	if b.objects[name] {
		return "객체"
	}
	if b.typ.Field(b.fields[name]).Type.Elem().Kind() == reflect.Bool {
		return "불리언"
	}
	return "문자열"
}

// Methods는 제출 경로 submitPath(layout의 *SubmitPath)가 받는 method와 필드다. method와 필드는 이름 순이다.
func Methods(submitPath string) []Method {
	var out []Method
	for method, body := range submitBodies[submitPath] {
		m := Method{Method: method}
		for name := range body.fields {
			m.Fields = append(m.Fields, Field{Name: name, Kind: body.want(name)})
		}
		slices.SortFunc(m.Fields, func(a, b Field) int { return strings.Compare(a.Name, b.Name) })
		out = append(out, m)
	}
	slices.SortFunc(out, func(a, b Method) int { return strings.Compare(a.Method, b.Method) })
	return out
}
