package clientid_test

import (
	"encoding/json/jsontext"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/clientid"
)

// JSON 타입마다 하나씩 든 값.
var jsonValues = map[string]string{
	"null": "null", "true": "true", "수": "1", "문자열": `"none"`, "빈 배열": "[]", "문자열 배열": `["none"]`, "빈 객체": "{}",
}

// fieldTypes는 문서의 필드와 그 필드가 받는 JSON 값의 이름이다.
var fieldTypes = map[string][]string{
	"client_id":                             {"문자열"},
	"client_name":                           {"문자열"},
	"token_endpoint_auth_method":            {"문자열"},
	"token_endpoint_auth_methods_supported": {"빈 배열", "문자열 배열"},
	"grant_types":                           {"빈 배열", "문자열 배열"},
	"response_types":                        {"빈 배열", "문자열 배열"},
	"redirect_uris":                         {"빈 배열", "문자열 배열"},
	"jwks":                                  {"빈 객체"},
	"jwks_uri":                              {"문자열"},
	"logo_uri":                              {"문자열"},
	"client_uri":                            {"문자열"},
	"policy_uri":                            {"문자열"},
	"tos_uri":                               {"문자열"},
}

func TestParseFieldTypes(t *testing.T) {
	for field, types := range fieldTypes {
		for name, v := range jsonValues {
			if slices.Contains(types, name) {
				continue
			}
			t.Run(field+"의 값이 "+name+"인 문서는 받지 않는다", func(t *testing.T) {
				_, err := parse(t, map[string]any{field: jsontext.Value(v)})
				requireInvalid(t, err)
			})
		}
	}
}

func TestParseArrayItems(t *testing.T) {
	items := map[string]string{"null 항목": `"code", null`, "수 항목": `"code", 1`, "배열 항목": `"code", []`}
	for _, field := range []string{"token_endpoint_auth_methods_supported", "grant_types", "response_types", "redirect_uris"} {
		for name, v := range items {
			t.Run(field+"에 "+name+"이 있는 문서는 받지 않는다", func(t *testing.T) {
				_, err := parse(t, map[string]any{field: jsontext.Value("[" + v + "]")})
				requireInvalid(t, err)
			})
		}
	}
}

func TestParseUnknownFields(t *testing.T) {
	t.Run("모르는 필드는 값의 타입과 관계없이 읽지 않는다", func(t *testing.T) {
		client, err := parse(t, map[string]any{
			"scope": 1, "application_type": jsontext.Value("null"), "software_statement": map[string]any{},
			"token_endpoint_auth_signing_alg": []int{1}, "Client_Secret": "x", "client_name#ko": 1,
		})
		require.NoError(t, err)
		assert.Equal(t, appID, client.ID)
	})
	t.Run("쓰지 않는 URI 필드에는 어떤 문자열도 받는다", func(t *testing.T) {
		_, err := parse(t, map[string]any{
			"logo_uri": "javascript:alert(1)", "client_uri": "", "policy_uri": "http://10.0.0.1/", "tos_uri": "x",
		})
		assert.NoError(t, err)
	})
}

func TestParseNotObject(t *testing.T) {
	bodies := map[string]string{
		"빈 본문": "", "null": "null", "배열": "[]", "문자열": `"a"`, "닫히지 않은 객체": `{"client_id":"` + appID + `"`,
		"이름이 겹친 멤버":     `{"client_id":"` + appID + `","client_id":"` + appID + `"}`,
		"UTF-8이 아닌 문자열": "{\"client_id\":\"" + appID + "\",\"client_name\":\"\xff\"}",
		"짝 없는 서로게이트":    `{"client_id":"` + appID + `","client_name":"\ud800"}`,
	}
	for name, body := range bodies {
		t.Run("본문이 "+name+"이면 받지 않는다", func(t *testing.T) {
			_, err := clientid.Parse(appID, []byte(body))
			requireInvalid(t, err)
		})
	}
}
