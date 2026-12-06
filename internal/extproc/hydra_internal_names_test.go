package extproc

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestWithIssuerNames(t *testing.T) {
	const added = "iss=https%3A%2F%2Fauth.example.com%2F"
	for _, c := range []struct{ name, location string }{
		{"이름이 iss로 끝나는 다른 값(miss)이 있는 쿼리", "https://app.example.com/cb?code=c1&miss=1"},
		{"이름이 iss로 시작하는 다른 값(issuer)이 있는 쿼리", "https://app.example.com/cb?code=c1&issuer=x"},
		{"값에 iss=가 들어 있는 쿼리", "https://app.example.com/cb?code=c1&state=iss%3Dx"},
		{"값이 iss인 쿼리", "https://app.example.com/cb?code=c1&state=iss"},
		{"대문자 ISS가 있는 쿼리", "https://app.example.com/cb?code=c1&ISS=x"},
		{"이름이 iss로 끝나는 다른 값이 있는 프래그먼트", "https://app.example.com/cb#code=c1&miss=1"},
		{"경로에 iss=가 들어 있는 주소", "https://app.example.com/iss=x/cb?code=c1"},
	} {
		t.Run(c.name+"에는 iss를 더한다", func(t *testing.T) {
			got, changed := withIssuer(c.location, testIssuer)
			require.True(t, changed)
			require.Equal(t, c.location+"&"+added, got)
		})
	}
	for _, c := range []struct{ name, location string }{
		{"쿼리 맨 앞에 iss가 있는 주소", "https://app.example.com/cb?iss=x&code=c1"},
		{"값 없는 iss가 있는 주소", "https://app.example.com/cb?code=c1&iss"},
	} {
		t.Run(c.name+"는 바꾸지 않는다", func(t *testing.T) {
			got, changed := withIssuer(c.location, testIssuer)
			require.False(t, changed)
			require.Equal(t, c.location, got)
		})
	}
}

func TestWithDiscoveryFieldsNames(t *testing.T) {
	const added = `"authorization_response_iss_parameter_supported":true`
	for _, c := range []struct{ name, body, want string }{
		{"안쪽 객체에 같은 이름의 필드가 있는 문서", `{"x":{"authorization_response_iss_parameter_supported":false}}`,
			`{"x":{"authorization_response_iss_parameter_supported":false},` + added + `}`},
		{"값이 필드 이름과 같은 문자열인 문서", `{"x":"authorization_response_iss_parameter_supported"}`,
			`{"x":"authorization_response_iss_parameter_supported",` + added + `}`},
		{"공백만 든 객체", "{ \n}", "{ \n" + added + "}"},
		{"끝 값이 중괄호로 끝나는 문자열인 문서", `{"x":"}"}`, `{"x":"}",` + added + `}`},
	} {
		t.Run(c.name+"에는 맨 바깥 객체 끝에 필드를 더한다", func(t *testing.T) {
			got := string(withDiscoveryFields([]byte(c.body), discoveryFields))
			require.JSONEq(t, c.want, got)
			require.Contains(t, got, added)
		})
	}
}

func TestWithIssuerInputForms(t *testing.T) {
	t.Run("form이 둘인 HTML은 마지막 </form> 앞에만 iss 입력을 더한다", func(t *testing.T) {
		got := string(withIssuerInput([]byte(`<form></form><form><input name="code"/></form>`), testIssuer))
		require.Equal(t, `<form></form><form><input name="code"/><input type="hidden" name="iss" value="https://auth.example.com/"/></form>`, got)
	})
	t.Run("값에 이스케이프된 name=iss 글자가 있는 HTML에도 iss 입력을 더한다", func(t *testing.T) {
		body := `<form><input type="hidden" name="state" value="name=&#34;iss&#34;"/></form>`
		got := string(withIssuerInput([]byte(body), testIssuer))
		require.Contains(t, got, `<input type="hidden" name="iss" value="https://auth.example.com/"/></form>`)
	})
}
