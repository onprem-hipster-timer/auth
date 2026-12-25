package extproc

import (
	"testing"

	"github.com/stretchr/testify/require"
)

const testIssuer = "https://auth.example.com/"

func TestWithIssuer(t *testing.T) {
	for _, c := range []struct{ name, location, want string }{
		{"쿼리 문자열의 성공 응답은 쿼리 끝에", "https://app.example.com/cb?code=c1&scope=openid&state=s1",
			"https://app.example.com/cb?code=c1&scope=openid&state=s1&iss=https%3A%2F%2Fauth.example.com%2F"},
		{"쿼리 문자열의 오류 응답은 쿼리 끝에", "https://app.example.com/cb?error=access_denied&state=s1",
			"https://app.example.com/cb?error=access_denied&state=s1&iss=https%3A%2F%2Fauth.example.com%2F"},
		{"redirect_uri에 쿼리가 있는 응답은 그 쿼리를 두고 끝에", "https://app.example.com/cb?app=1&code=c1",
			"https://app.example.com/cb?app=1&code=c1&iss=https%3A%2F%2Fauth.example.com%2F"},
		{"프래그먼트의 응답은 프래그먼트 끝에", "https://app.example.com/cb#code=c1&state=s1",
			"https://app.example.com/cb#code=c1&state=s1&iss=https%3A%2F%2Fauth.example.com%2F"},
		{"redirect_uri에 쿼리가 있는 프래그먼트 응답은 쿼리를 두고 프래그먼트 끝에", "https://app.example.com/cb?app=1#access_token=a",
			"https://app.example.com/cb?app=1#access_token=a&iss=https%3A%2F%2Fauth.example.com%2F"},
		{"빈 프래그먼트는 프래그먼트에", "https://app.example.com/cb#", "https://app.example.com/cb#iss=https%3A%2F%2Fauth.example.com%2F"},
		{"빈 쿼리는 쿼리에", "https://app.example.com/cb?", "https://app.example.com/cb?iss=https%3A%2F%2Fauth.example.com%2F"},
		{"쿼리가 없는 주소는 새 쿼리로", "http://127.0.0.1:9/cb", "http://127.0.0.1:9/cb?iss=https%3A%2F%2Fauth.example.com%2F"},
	} {
		t.Run(c.name+" iss를 더한다", func(t *testing.T) {
			got, changed := withIssuer(c.location, testIssuer)
			require.True(t, changed)
			require.Equal(t, c.want, got)
		})
	}
	for _, c := range []struct{ name, location string }{
		{"쿼리에 iss가 있는 주소", "https://app.example.com/cb?code=c1&iss=https%3A%2F%2Fauth.example.com%2F"},
		{"프래그먼트에 iss가 있는 주소", "https://app.example.com/cb#code=c1&iss=x"},
		{"빈 주소", ""},
	} {
		t.Run(c.name+"는 바꾸지 않는다", func(t *testing.T) {
			got, changed := withIssuer(c.location, testIssuer)
			require.False(t, changed)
			require.Equal(t, c.location, got)
		})
	}
}

// formPostHTML은 Hydra v26.2.0이 response_mode form_post 인가 응답으로 보내는 HTML의 모양이다.
const formPostHTML = `<html>
   <head>
      <title>Submit This Form</title>
   </head>
   <body onload="javascript:document.forms[0].submit()">
      <form method="post" action="http://127.0.0.1:9/callback">
		      <input type="hidden" name="code" value="c1"/>
		      <input type="hidden" name="state" value="s1"/>
      </form>
   </body>
</html>`

func TestWithIssuerInput(t *testing.T) {
	t.Run("form_post HTML은 </form> 앞에 iss hidden 입력을 HTML 이스케이프해 더한다", func(t *testing.T) {
		got := string(withIssuerInput([]byte(formPostHTML), `https://auth.example.com/?a=1&b="2"`))
		want := `<input type="hidden" name="iss" value="https://auth.example.com/?a=1&amp;b=&#34;2&#34;"/></form>`
		require.Contains(t, got, want)
		require.Len(t, got, len(formPostHTML)+len(want)-len("</form>"))
	})
	for name, body := range map[string]string{
		"iss 입력이 이미 있는 HTML": `<form><input type="hidden" name="iss" value="x"/></form>`,
		"</form>이 없는 HTML":   `<html><body>오류</body></html>`,
	} {
		t.Run(name+"은 바꾸지 않는다", func(t *testing.T) {
			require.Equal(t, body, string(withIssuerInput([]byte(body), testIssuer)))
		})
	}
}

func TestWithDiscoveryFields(t *testing.T) {
	for _, c := range []struct{ name, body, want string }{
		{"필드가 있는 문서는 다른 필드를 그대로 두고", `{"issuer":"https://auth.example.com/","b":[1, 2]}`,
			`{"issuer":"https://auth.example.com/","b":[1, 2],"authorization_response_iss_parameter_supported":true}`},
		{"끝에 줄바꿈이 있는 문서에도", "{\"issuer\":\"x\"}\n", "{\"issuer\":\"x\",\"authorization_response_iss_parameter_supported\":true}\n"},
		{"전달하지 않는 엔드포인트의 필드가 가운데와 끝에 있는 문서는 그 필드를 빼고",
			`{"issuer":"x","device_authorization_endpoint":"y","b":[1, 2],"credentials_endpoint_draft_00":"z","credentials_supported_draft_00":[{"a":1}]}`,
			`{"issuer":"x","b":[1, 2],"authorization_response_iss_parameter_supported":true}`},
		{"전달하지 않는 엔드포인트의 필드로 시작하는 문서는 그 필드를 빼고", `{"device_authorization_endpoint":"y" , "issuer":"x"}`,
			`{"issuer":"x","authorization_response_iss_parameter_supported":true}`},
		{"전달하지 않는 엔드포인트의 필드만 있는 문서는 그 필드를 빼고", `{"device_authorization_endpoint":"y"}`,
			`{"authorization_response_iss_parameter_supported":true}`},
		{"안쪽 객체와 값에 있는 같은 이름은 그대로 두고", `{"x":{"device_authorization_endpoint":1},"y":"device_authorization_endpoint"}`,
			`{"x":{"device_authorization_endpoint":1},"y":"device_authorization_endpoint","authorization_response_iss_parameter_supported":true}`},
		{"빈 객체에도", `{}`, `{"authorization_response_iss_parameter_supported":true}`},
	} {
		t.Run(c.name+" 필드를 더한다", func(t *testing.T) {
			require.JSONEq(t, c.want, string(withDiscoveryFields([]byte(c.body), discoveryFields)))
		})
	}
	t.Run("다른 필드의 숫자와 문자열은 받은 표기대로 둔다", func(t *testing.T) {
		got := string(withDiscoveryFields([]byte(`{"n":12345678901234567890.10,"s":"a\/b"}`), discoveryFields))
		require.Contains(t, got, `"n":12345678901234567890.10`)
		require.Contains(t, got, `"s":"a\/b"`)
	})
	for name, body := range map[string]string{
		"필드가 이미 있는 문서":      `{"authorization_response_iss_parameter_supported":false}`,
		"JSON 배열":           `[1]`,
		"뺄 필드가 있고 끝이 잘린 객체": `{"issuer":"x","device_authorization_endpoint":"y"`,
		"null":        `null`,
		"JSON이 아닌 본문": `<html></html>`,
		"이름이 겹치는 객체":  `{"a":1,"a":2}`,
		"끝이 잘린 객체":    `{"issuer":"x"`,
		"빈 본문":        ``,
	} {
		t.Run(name+"은 바꾸지 않는다", func(t *testing.T) {
			require.Equal(t, body, string(withDiscoveryFields([]byte(body), discoveryFields)))
		})
	}
}
