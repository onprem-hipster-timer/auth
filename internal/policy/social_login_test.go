package policy

import (
	"testing"

	"github.com/stretchr/testify/require"
)

const (
	formType = "application/x-www-form-urlencoded"
	jsonType = "application/json"
)

// oidcEmailCase는 withoutOIDCEmail에 넣는 본문과 돌려받을 본문이다.
type oidcEmailCase struct {
	name        string
	contentType string
	body        string
	want        string
	ok          bool
}

func runWithoutOIDCEmail(t *testing.T, cases []oidcEmailCase) {
	t.Helper()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, ok := withoutOIDCEmail(c.contentType, []byte(c.body))
			require.Equal(t, c.ok, ok, "withoutOIDCEmail(%q, %q)", c.contentType, c.body)
			if ok {
				require.Equal(t, c.want, string(got), "withoutOIDCEmail(%q, %q)", c.contentType, c.body)
			}
		})
	}
}

func TestWithoutOIDCEmailForm(t *testing.T) {
	runWithoutOIDCEmail(t, []oidcEmailCase{
		{"폼 소셜 제출이면 traits.email을 빼고 다시 인코딩한다", formType,
			"method=oidc&provider=example&traits.email=a%40b.c&traits.name=%ED%99%8D+x", "method=oidc&provider=example&traits.name=%ED%99%8D+x", true},
		{"Content-Type에 대소문자·공백·charset이 붙은 폼도 폼으로 읽는다", " Application/X-WWW-Form-Urlencoded ; charset=utf-8",
			"method=oidc&traits.email=a", "method=oidc", true},
		{"폼 소셜 제출에 traits.email이 두 번 오면 모두 뺀다", formType,
			"traits.email=a&method=oidc&traits.email=b", "method=oidc", true},
		{"폼 traits.email 키는 대소문자를 구분해 Traits.Email은 남긴다", formType,
			"method=oidc&Traits.Email=a", "Traits.Email=a&method=oidc", true},
		{"폼 method가 oidc가 아니면 본문을 그대로 둔다", formType,
			"method=password&traits.email=a", "method=password&traits.email=a", true},
		{"폼 method 키는 대소문자를 구분해 METHOD=oidc는 소셜 제출로 보지 않는다", formType,
			"METHOD=oidc&traits.email=a", "METHOD=oidc&traits.email=a", true},
		{"폼에 method가 두 번 오면 읽을 수 없다", formType, "method=oidc&method=oidc&traits.email=a", "", false},
		{"폼이 UTF-8이 아니면 읽을 수 없다", formType, "method=oidc&x=\xff", "", false},
		{"빈 폼은 그대로 둔다", formType, "", "", true},
		{"폼 소셜 제출에 잘못된 퍼센트 인코딩이 있으면 읽을 수 없다", formType, "method=oidc&a=%zz", "", false},
		{"폼 비밀번호 제출이어도 잘못된 퍼센트 인코딩이 있으면 읽을 수 없다", formType, "method=password&a=%zz", "", false},
		{"폼에 세미콜론이 있으면 읽을 수 없다", formType, "method=oidc;traits.email=a", "", false},
		{"Content-Type의 매개변수가 깨져도 미디어 타입이 폼이면 폼으로 읽는다", formType + "; charset",
			"method=oidc&traits.email=a", "method=oidc", true},
	})
}

func TestWithoutOIDCEmailJSON(t *testing.T) {
	runWithoutOIDCEmail(t, []oidcEmailCase{
		{"JSON 소셜 제출이면 traits의 email을 뺀다", jsonType,
			`{"method":"oidc","provider":"example","traits":{"email":"a@b.c","name":"홍"}}`, `{"method":"oidc","provider":"example","traits":{"name":"홍"}}`, true},
		{"JSON 키는 대소문자 구분 없이 method·traits·email을 찾는다", jsonType,
			`{"Method":"oidc","TRAITS":{"Email":"a","name":"n"}}`, `{"Method":"oidc","TRAITS":{"name":"n"}}`, true},
		{"JSON traits가 객체가 아니면 traits를 통째로 뺀다", jsonType,
			`{"method":"oidc","traits":"x","a":1}`, `{"a":1,"method":"oidc"}`, true},
		{"JSON 소셜 제출의 큰 정수는 원래 표기대로 다시 쓴다", jsonType,
			`{"method":"oidc","n":12345678901234567890123,"traits":{"email":"a","x":0.10}}`, `{"method":"oidc","n":12345678901234567890123,"traits":{"x":0.10}}`, true},
		{"JSON 최상위 키가 대소문자까지 같게 겹쳐도 읽을 수 없다", jsonType, `{"method":"oidc","method":"oidc"}`, "", false},
		{"JSON traits가 없으면 같은 내용으로 다시 쓴다", jsonType,
			`{ "method" : "oidc", "n": 1.50, "u": "<&>" }`, `{"method":"oidc","n":1.50,"u":"<&>"}`, true},
		{"JSON method가 oidc가 아니면 본문을 그대로 둔다", jsonType,
			`{"method":"password","traits":{"email":"a"}}`, `{"method":"password","traits":{"email":"a"}}`, true},
		{"JSON method가 문자열이 아니면 본문을 그대로 둔다", jsonType,
			`{"method":["oidc"],"traits":{"email":"a"}}`, `{"method":["oidc"],"traits":{"email":"a"}}`, true},
		{"JSON 최상위가 객체가 아니면 본문을 그대로 둔다", jsonType, `["method","oidc"]`, `["method","oidc"]`, true},
		{"JSON 최상위 키가 대소문자만 달리 겹치면 읽을 수 없다", jsonType, `{"method":"oidc","Method":"password"}`, "", false},
		{"JSON 안쪽 객체의 키가 겹쳐도 읽을 수 없다", jsonType, `{"method":"password","a":[{"x":1,"x":2}]}`, "", false},
		{"JSON 뒤에 다른 값이 이어지면 읽을 수 없다", jsonType, `{"method":"oidc"}{}`, "", false},
		{"JSON 수가 float64 범위를 넘으면 읽을 수 없다", jsonType, `{"method":"oidc","x":1e400}`, "", false},
		{"깨진 JSON은 읽을 수 없다", jsonType, `{"method":"oidc"`, "", false},
		{"빈 JSON 본문은 읽을 수 없다", jsonType, "", "", false},
		{"JSON이 UTF-8이 아니면 읽을 수 없다", jsonType, "{\"method\":\"oidc\",\"x\":\"\xff\"}", "", false},
		{"Content-Type이 없으면 JSON으로 읽는다", "", `{"method":"oidc","traits":{"email":"a"}}`, `{"method":"oidc","traits":{}}`, true},
	})
}
