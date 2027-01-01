package tokenrequest_test

import (
	"encoding/base64"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/onprem-hipster-timer/auth/internal/clientid/oauthflow/internal/tokenrequest"
)

func TestClientID(t *testing.T) {
	const (
		id        = "https://client.example.com/oauth/client.json"
		form      = "application/x-www-form-urlencoded"
		multipart = "multipart/form-data; boundary=b0"
		assertion = "&client_assertion_type=urn%3Aietf%3Aparams%3Aoauth%3Aclient-assertion-type%3Ajwt-bearer"
	)
	escaped := url.QueryEscape(id)
	basic := "Basic " + base64.StdEncoding.EncodeToString([]byte(escaped+":"))
	signed := "&client_assertion=e30." + base64.RawURLEncoding.EncodeToString([]byte(`{"sub":"`+id+`"}`)) + ".c2ln"
	part := "--b0\r\nContent-Disposition: form-data; name=\"client_id\"\r\n\r\n" + id + "\r\n--b0--\r\n"
	for name, tc := range map[string]struct{ contentType, authorization, body, want string }{
		"본문의 client_id를 읽는다":                              {form, "", "client_id=" + escaped, id},
		"멀티파트 본문의 client_id를 읽는다":                         {multipart, "", part, id},
		"Basic 인증의 id를 본문의 client_id보다 먼저 읽는다":            {form, basic, "client_id=c1", id},
		"client_assertion_type이 있으면 Basic 인증의 id를 읽지 않는다": {form, basic, "client_id=c1" + assertion, "c1"},
		"client_id가 없으면 client_assertion의 sub를 읽는다":       {form, "", "a=1" + assertion + signed, id},
		"client_id가 있으면 client_assertion의 sub를 읽지 않는다":    {form, "", "client_id=c1" + assertion + signed, "c1"},
		"client_id가 여럿이면 첫 값을 읽는다":                        {form, "", "client_id=" + escaped + "&client_id=c1", id},
		"읽을 수 없는 항목이 섞인 본문에서도 client_id를 읽는다":             {form, "", "client_id=" + escaped + "&%zz", id},
		"읽을 수 없는 멀티파트 본문에는 id가 없다":                        {multipart, basic, "--x", ""},
		"Basic 인증의 id를 풀 수 없으면 id가 없다":                    {form, "Basic " + base64.StdEncoding.EncodeToString([]byte("%zz:")), "client_id=c1", ""},
		"Content-Type이 폼이 아니면 본문의 client_id를 읽지 않는다":      {"application/json", "", "client_id=" + escaped, ""},
		"Content-Type이 없으면 본문의 client_id를 읽지 않는다":         {"", "", "client_id=" + escaped, ""},
	} {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, tc.want, tokenrequest.ClientID(t.Context(), tc.contentType, tc.authorization, []byte(tc.body)))
		})
	}
}
