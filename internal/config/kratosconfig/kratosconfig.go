// Package kratosconfig는 deploy/kratos/kratos.yml 뒤에 읽는 Kratos 추가 설정을 만든다. policy 이미지(cmd/policy config)가
// 시작할 때 환경 변수로 읽은 Hooks로 만들어 Kratos와 공유하는 볼륨에 쓴다. 추가 설정은 policy 서비스와 승인 서비스가 기대는
// 설정(settings)을 언제나 담는다. Kratos는 뒤에 읽은 파일의 값으로 앞 파일의 같은 키를 바꾸고 목록은 통째로 바꾸므로, kratos.yml에서
// 이 키를 바꿔도 적용되지 않는다.
package kratosconfig

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"golang.org/x/net/http/httpguts"

	"github.com/onprem-hipster-timer/auth/internal/config/envvar"
)

// loginAfterPassword는 비밀번호 로그인 직후의 훅을 두는 Kratos 설정 키다.
const loginAfterPassword = "selfservice.flows.login.after.password"

// HookPaths는 훅을 호출하는 시점(Kratos 설정 키)마다 Hooks.URL 뒤에 붙이는 경로다.
var HookPaths = map[string]string{
	loginAfterPassword:                          "/login",
	"selfservice.flows.settings.after.profile":  "/settings/profile",
	"selfservice.flows.settings.after.password": "/settings/password",
	"selfservice.flows.settings.after.oidc":     "/settings/oidc",
}

// FromEnv는 훅 환경 변수(envvar.Config)를 읽는다. 훅 주소와 Authorization 값이 둘 다 비어 있으면 SchemaID만 있는 Hooks다.
// 값을 사용할 수 없으면 이유를 한 줄로 적은 오류를 반환한다. 오류에는 헤더 값을 넣지 않는다.
func FromEnv() (Hooks, error) {
	h := Hooks{
		URL:           strings.TrimSpace(envvar.KratosHookURL.Value()),
		Authorization: envvar.KratosHookAuthorization.Value(),
		SchemaID:      envvar.GuestSchemaID.Value(),
	}
	if h.SchemaID == DefaultSchemaID {
		return Hooks{}, fmt.Errorf("%s가 회원 identity schema id(%s)와 같음", envvar.GuestSchemaID.Name, DefaultSchemaID)
	}
	switch {
	case h.URL == "" && h.Authorization == "":
		return Hooks{SchemaID: h.SchemaID}, nil
	case h.URL == "" || h.Authorization == "":
		return Hooks{}, fmt.Errorf("%s와 %s는 함께 설정해야 함", envvar.KratosHookURL.Name, envvar.KratosHookAuthorization.Name)
	}
	u, err := url.Parse(h.URL)
	if err != nil || u.Scheme != "http" && u.Scheme != "https" || u.Host == "" || u.RawQuery != "" || u.Fragment != "" {
		return Hooks{}, fmt.Errorf("%s가 http, https 주소가 아님: %q", envvar.KratosHookURL.Name, h.URL)
	}
	h.URL = strings.TrimSuffix(h.URL, "/")
	if !httpguts.ValidHeaderFieldValue(h.Authorization) || strings.TrimSpace(h.Authorization) != h.Authorization {
		return Hooks{}, errors.New(envvar.KratosHookAuthorization.Name + "를 헤더 값으로 사용할 수 없음")
	}
	if h.SchemaID == "" {
		return Hooks{}, errors.New(envvar.GuestSchemaID.Name + "가 비어 있음")
	}
	return h, nil
}

// 훅 요청 본문(Jsonnet). schema가 %s인 identity가 아니면 호출하지 않는다('cancel').
const (
	loginBody = `function(ctx) if ctx.identity.schema_id != %s then error 'cancel' else {
  identity_id: ctx.identity.id,
  schema_id: ctx.identity.schema_id,
}
`
	settingsBody = `function(ctx) if ctx.identity.schema_id != %s then error 'cancel' else {
  identity_id: ctx.identity.id,
  schema_id: ctx.identity.schema_id,
  traits: ctx.identity.traits,
}
`
)

// Kratos 설정의 훅 이름과 주소 키.
const (
	hookKey = "hook"
	urlKey  = "url"
)

// 훅을 추가하는 목록에서 web hook 다음에 두는 훅.
var (
	requireVerifiedAddress = map[string]any{hookKey: "require_verified_address"}
	revokeActiveSessions   = map[string]any{hookKey: "revoke_active_sessions"}
)

// Render는 h로 만든 Kratos 추가 설정(JSON)이다. 언제나 settings(h)를 담는다.
func Render(h Hooks) ([]byte, error) {
	config, err := settings(h)
	if err != nil {
		return nil, err
	}
	out, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(out, '\n'), nil
}

// hookLists는 h로 만든 훅 목록이다. 키는 HookPaths의 설정 키이고, h.URL이 있으면 목록 맨 앞에 web hook을 둔다.
func hookLists(h Hooks) (map[string][]map[string]any, error) {
	lists := map[string][]map[string]any{
		loginAfterPassword:                          {requireVerifiedAddress},
		"selfservice.flows.settings.after.profile":  {},
		"selfservice.flows.settings.after.password": {revokeActiveSessions},
		"selfservice.flows.settings.after.oidc":     {},
	}
	if h.URL == "" {
		return lists, nil
	}
	schema, err := json.Marshal(h.SchemaID)
	if err != nil {
		return nil, err
	}
	for key, list := range lists {
		body := settingsBody
		if key == loginAfterPassword {
			body = loginBody
		}
		lists[key] = append([]map[string]any{webHook(h, key, fmt.Sprintf(body, schema))}, list...)
	}
	return lists, nil
}

// webHook은 key 시점에 body(Jsonnet)를 h.URL+HookPaths[key]로 POST하는 web hook이다.
func webHook(h Hooks, key, body string) map[string]any {
	return map[string]any{hookKey: "web_hook", "config": map[string]any{
		urlKey:   h.URL + HookPaths[key],
		"method": "POST",
		"body":   "base64://" + base64.StdEncoding.EncodeToString([]byte(body)),
		// 애플리케이션의 거부 응답(messages)을 플로우의 오류로 반환한다
		"response": map[string]any{"parse": true},
		"auth": map[string]any{"type": "api_key", "config": map[string]any{
			"name": "Authorization", "value": h.Authorization, "in": "header",
		}},
	}}
}
