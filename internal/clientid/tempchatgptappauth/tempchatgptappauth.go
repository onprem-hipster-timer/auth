// Package tempchatgptappauth는 ChatGPT가 앱마다 공개하는 문서(https://chatgpt.com/oauth/<앱>/client.json)의 클라이언트를 토큰
// 엔드포인트 인증 없이(none) 등록하게 한다. 이 문서는 private_key_jwt를 고르고 none도 지원하지만, 이 클라이언트의 토큰 요청에는
// client_assertion이 없고 PKCE 값만 있다. ChatGPT 자체의 문서(https://chatgpt.com/oauth/client.json)와 그 밖의 문서는 바꾸지
// 않는다.
//
// Deprecated: ChatGPT의 앱별 클라이언트가 문서의 token_endpoint_auth_method로 토큰 요청을 인증하면 이 패키지를 지운다
// (https://community.openai.com/t/1430461).
package tempchatgptappauth

import (
	"encoding/json/v2"
	"regexp"
	"slices"

	"github.com/onprem-hipster-timer/auth/internal/clientid"
)

// appID는 앱별 문서의 client_id다.
var appID = regexp.MustCompile(`^https://chatgpt\.com/oauth/[^/?#]+/client\.json$`)

// Auth는 client_id가 id인 문서 body의 클라이언트를 등록할 인증 방식이다. id가 앱별 문서이고 body의
// token_endpoint_auth_methods_supported에 none이 있으면 none이고, 그 밖에는 문서대로 읽은 documented 그대로다.
func Auth(id string, body []byte, documented clientid.Auth) clientid.Auth {
	var document struct {
		Supported []string `json:"token_endpoint_auth_methods_supported"`
	}
	if !appID.MatchString(id) || json.Unmarshal(body, &document) != nil ||
		!slices.Contains(document.Supported, clientid.AuthNone) {
		return documented
	}
	return clientid.Auth{Method: clientid.AuthNone}
}
