// Package kratosconfig는 deploy/kratos/kratos.yml 뒤에 읽는 Kratos 추가 설정을 만든다. policy 이미지(cmd/policy config)가
// 시작할 때 환경 변수로 읽은 Hooks와 APIToken으로 만들어 Kratos와 공유하는 볼륨에 쓴다. Kratos는 뒤에 읽은 파일의 목록으로 앞 파일의 목록을
// 통째로 바꾸므로, 훅을 추가하는 목록에는 kratos.yml의 훅도 같은 순서로 다시 적는다.
package kratosconfig

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"golang.org/x/net/http/httpguts"

	"github.com/onprem-hipster-timer/auth/internal/policy"
)

// Hooks는 Kratos가 애플리케이션을 호출하는 web hook 설정이다. URL이 비어 있으면 훅을 설정하지 않는다.
type Hooks struct {
	// URL은 훅 주소의 기준이다. 경로 HookPaths를 붙여 호출한다
	URL string
	// Authorization은 훅 요청의 Authorization 헤더 값이다. Kratos는 로그에 이 헤더의 값을 남기지 않는다
	Authorization string
	// SchemaID는 게스트 identity schema id다. 이 schema의 identity에 대해서만 호출한다
	SchemaID string
}

// HookPaths는 훅을 호출하는 시점(Kratos 설정 키)마다 Hooks.URL 뒤에 붙이는 경로다.
var HookPaths = map[string]string{
	"selfservice.flows.login.after.password":    "/login",
	"selfservice.flows.settings.after.profile":  "/settings/profile",
	"selfservice.flows.settings.after.password": "/settings/password",
	"selfservice.flows.settings.after.oidc":     "/settings/oidc",
}

// FromEnv는 훅 환경 변수(policy.ConfigEnvVars)를 읽는다. 둘 다 비어 있으면 빈 Hooks다. 값을 사용할 수 없으면 이유를 한 줄로
// 적은 오류를 반환한다. 오류에는 헤더 값을 넣지 않는다.
func FromEnv() (Hooks, error) {
	h := Hooks{
		URL:           strings.TrimSpace(policy.KratosHookURLEnv.Value()),
		Authorization: policy.KratosHookAuthorizationEnv.Value(),
		SchemaID:      policy.GuestSchemaIDEnv.Value(),
	}
	switch {
	case h.URL == "" && h.Authorization == "":
		return Hooks{}, nil
	case h.URL == "" || h.Authorization == "":
		return Hooks{}, fmt.Errorf("%s와 %s는 함께 설정해야 함", policy.KratosHookURLEnv.Name, policy.KratosHookAuthorizationEnv.Name)
	}
	u, err := url.Parse(h.URL)
	if err != nil || u.Scheme != "http" && u.Scheme != "https" || u.Host == "" || u.RawQuery != "" || u.Fragment != "" {
		return Hooks{}, fmt.Errorf("%s가 http, https 주소가 아님: %q", policy.KratosHookURLEnv.Name, h.URL)
	}
	h.URL = strings.TrimSuffix(h.URL, "/")
	if !httpguts.ValidHeaderFieldValue(h.Authorization) || strings.TrimSpace(h.Authorization) != h.Authorization {
		return Hooks{}, errors.New(policy.KratosHookAuthorizationEnv.Name + "를 헤더 값으로 사용할 수 없음")
	}
	if h.SchemaID == "" {
		return Hooks{}, errors.New(policy.GuestSchemaIDEnv.Name + "가 비어 있음")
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

const hookKey = "hook"

// kratos.yml에 있는 훅. 훅을 추가하는 목록에 web hook 다음으로 다시 적는다.
var (
	loginAfterPassword    = map[string]any{hookKey: "require_verified_address"}
	settingsAfterPassword = map[string]any{hookKey: "revoke_active_sessions"}
)

// Render는 h와 token으로 만든 Kratos 추가 설정(JSON)이다. h.URL과 token.Audience가 모두 비어 있으면 빈 객체다.
func Render(h Hooks, token APIToken) ([]byte, error) {
	config := map[string]any{}
	tokenizer, err := tokenizer(token)
	if err != nil {
		return nil, err
	}
	if tokenizer != nil {
		config["session"] = map[string]any{"whoami": map[string]any{"tokenizer": tokenizer}}
	}
	if h.URL != "" {
		schema, err := json.Marshal(h.SchemaID)
		if err != nil {
			return nil, err
		}
		login := fmt.Sprintf(loginBody, schema)
		settings := fmt.Sprintf(settingsBody, schema)
		webHook := func(key, body string) map[string]any {
			return map[string]any{hookKey: "web_hook", "config": map[string]any{
				"url":    h.URL + HookPaths[key],
				"method": "POST",
				"body":   "base64://" + base64.StdEncoding.EncodeToString([]byte(body)),
				// 애플리케이션의 거부 응답(messages)을 플로우의 오류로 반환한다
				"response": map[string]any{"parse": true},
				"auth": map[string]any{"type": "api_key", "config": map[string]any{
					"name": "Authorization", "value": h.Authorization, "in": "header",
				}},
			}}
		}
		hooks := func(list ...map[string]any) map[string]any { return map[string]any{"hooks": list} }
		config["selfservice"] = map[string]any{"flows": map[string]any{
			"login": map[string]any{"after": map[string]any{
				"password": hooks(webHook("selfservice.flows.login.after.password", login), loginAfterPassword),
			}},
			"settings": map[string]any{"after": map[string]any{
				"profile":  hooks(webHook("selfservice.flows.settings.after.profile", settings)),
				"password": hooks(webHook("selfservice.flows.settings.after.password", settings), settingsAfterPassword),
				"oidc":     hooks(webHook("selfservice.flows.settings.after.oidc", settings)),
			}},
		}}
	}
	out, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(out, '\n'), nil
}
