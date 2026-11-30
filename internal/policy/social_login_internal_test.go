package policy

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
	"github.com/onprem-hipster-timer/auth/internal/policy/internal/submission"
)

const (
	formType = "application/x-www-form-urlencoded"
	jsonType = "application/json"
)

// oidcEmailCase는 가입 제출 본문과 소셜 로그인 단계를 거쳐 넘기는 본문이다. ok가 false면 본문을 읽지 못한다.
type oidcEmailCase struct {
	name        string
	contentType string
	body        string
	want        string
	ok          bool
}

func runDropOIDCEmail(t *testing.T, cases []oidcEmailCase) {
	t.Helper()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			sub, err := submission.Read(layout.RegistrationSubmitPath, c.contentType, []byte(c.body))
			require.Equal(t, c.ok, err == nil, "submission.Read(%q, %q): %v", c.contentType, c.body, err)
			if !c.ok {
				return
			}
			r := &request{submitPath: layout.RegistrationSubmitPath, submission: sub}
			require.NoError(t, dropOIDCEmail(r))
			got, err := sub.Encode()
			require.NoError(t, err)
			require.Equal(t, c.want, string(got))
		})
	}
}

func TestDropOIDCEmailForm(t *testing.T) {
	runDropOIDCEmail(t, []oidcEmailCase{
		{"폼 소셜 제출이면 traits.email을 빼고 다시 인코딩한다", formType,
			"method=oidc&provider=example&traits.email=a%40b.c&traits.name=%ED%99%8D+x", "method=oidc&provider=example&traits.name=%ED%99%8D+x", true},
		{"Content-Type에 대소문자·공백·charset이 붙은 폼도 폼으로 읽는다", " Application/X-WWW-Form-Urlencoded ; charset=utf-8",
			"method=oidc&traits.email=a", "method=oidc", true},
		{"폼 traits.email 키는 대소문자 구분 없이 찾아 Traits.Email도 뺀다", formType,
			"method=oidc&Traits.Email=a&traits.name=n", "method=oidc&traits.name=n", true},
		{"폼 method가 oidc가 아니면 traits.email을 두고 키를 정렬해 넘긴다", formType,
			"traits.email=a&method=password", "method=password&traits.email=a", true},
		{"폼 METHOD=oidc도 method 키로 바꿔 소셜 제출로 본다", formType,
			"METHOD=oidc&traits.email=a", "method=oidc", true},
		{"폼 소셜 제출에 traits.email이 두 번 오면 읽을 수 없다", formType, "traits.email=a&method=oidc&traits.email=b", "", false},
		{"폼에 method가 두 번 오면 읽을 수 없다", formType, "method=oidc&method=oidc&traits.email=a", "", false},
		{"폼이 UTF-8이 아니면 읽을 수 없다", formType, "method=oidc&traits.x=\xff", "", false},
		{"빈 폼은 method가 없어 읽을 수 없다", formType, "", "", false},
		{"폼 소셜 제출에 잘못된 퍼센트 인코딩이 있으면 읽을 수 없다", formType, "method=oidc&provider=%zz", "", false},
		{"폼에 세미콜론이 있으면 읽을 수 없다", formType, "method=oidc;traits.email=a", "", false},
		{"Content-Type의 매개변수가 깨져도 미디어 타입이 폼이면 폼으로 읽는다", formType + "; charset",
			"method=oidc&traits.email=a", "method=oidc", true},
	})
}

func TestDropOIDCEmailJSON(t *testing.T) {
	runDropOIDCEmail(t, []oidcEmailCase{
		{"JSON 소셜 제출이면 traits의 email을 뺀다", jsonType,
			`{"method":"oidc","provider":"example","traits":{"email":"a@b.c","name":"홍"}}`, `{"method":"oidc","provider":"example","traits":{"name":"홍"}}`, true},
		{"JSON 키는 대소문자 구분 없이 method·traits·email을 찾고 method·traits는 정의된 이름으로 쓴다", jsonType,
			`{"Method":"oidc","TRAITS":{"Email":"a","name":"n"}}`, `{"method":"oidc","traits":{"name":"n"}}`, true},
		{"JSON traits의 나머지 값은 받은 순서와 표기대로 쓴다", jsonType,
			`{"method":"oidc","traits":{"z":0.10,"email":"a","a":{"n":null,"s":"é"}}}`, `{"method":"oidc","traits":{"z":0.10,"a":{"n":null,"s":"é"}}}`, true},
		{"JSON 소셜 제출의 큰 정수는 원래 표기대로 다시 쓴다", jsonType,
			`{"method":"oidc","transient_payload":{"n":12345678901234567890123},"traits":{"email":"a","x":0.10}}`,
			`{"method":"oidc","traits":{"x":0.10},"transient_payload":{"n":12345678901234567890123}}`, true},
		{"JSON traits가 없으면 같은 내용으로 다시 쓴다", jsonType,
			`{ "transient_payload" : {"n": 1.50, "u": "<&>"}, "method" : "oidc" }`, `{"method":"oidc","transient_payload":{"n":1.50,"u":"<&>"}}`, true},
		{"JSON method가 oidc가 아니면 traits.email을 두고 필드 순서대로 쓴다", jsonType,
			`{"traits":{"email":"a"},"method":"password"}`, `{"method":"password","traits":{"email":"a"}}`, true},
		{"JSON traits가 객체가 아니면 읽을 수 없다", jsonType, `{"method":"oidc","traits":"x"}`, "", false},
		{"JSON method가 문자열이 아니면 읽을 수 없다", jsonType, `{"method":["oidc"],"traits":{"email":"a"}}`, "", false},
		{"JSON 최상위가 객체가 아니면 읽을 수 없다", jsonType, `["method","oidc"]`, "", false},
		{"JSON 최상위 키가 대소문자까지 같게 겹치면 읽을 수 없다", jsonType, `{"method":"oidc","method":"oidc"}`, "", false},
		{"JSON 최상위 키가 대소문자만 달리 겹치면 읽을 수 없다", jsonType, `{"method":"oidc","Method":"password"}`, "", false},
		{"JSON 안쪽 객체의 키가 겹쳐도 읽을 수 없다", jsonType, `{"method":"oidc","transient_payload":{"a":[{"x":1,"x":2}]}}`, "", false},
		{"JSON 뒤에 다른 값이 이어지면 읽을 수 없다", jsonType, `{"method":"oidc"}{}`, "", false},
		{"JSON 수가 float64 범위를 넘으면 읽을 수 없다", jsonType, `{"method":"oidc","transient_payload":{"x":1e400}}`, "", false},
		{"깨진 JSON은 읽을 수 없다", jsonType, `{"method":"oidc"`, "", false},
		{"빈 JSON 본문은 읽을 수 없다", jsonType, "", "", false},
		{"JSON이 UTF-8이 아니면 읽을 수 없다", jsonType, "{\"method\":\"oidc\",\"provider\":\"\xff\"}", "", false},
		{"Content-Type이 없으면 읽을 수 없다", "", `{"method":"oidc","traits":{"email":"a"}}`, "", false},
	})
}
