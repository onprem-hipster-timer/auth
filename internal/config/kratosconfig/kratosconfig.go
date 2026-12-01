// Package kratosconfig는 deploy/kratos/kratos.yml 뒤에 읽는 Kratos 추가 설정을 만든다. policy 이미지(cmd/policy config)가
// 시작할 때 환경 변수로 읽은 Hooks로 만들어 Kratos와 공유하는 볼륨에 쓴다. 추가 설정은 policy 서비스와 인가 서비스가 기대는
// 설정(settings)을 언제나 담는다. Kratos는 뒤에 읽은 파일의 값으로 앞 파일의 같은 키를 바꾸고 목록은 통째로 바꾸므로, kratos.yml에서
// 이 키를 바꿔도 적용되지 않는다.
package kratosconfig

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"golang.org/x/net/http/httpguts"

	"github.com/onprem-hipster-timer/auth/internal/config/envvar"
)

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
		return Hooks{}, errors.New(envvar.KratosHookURL.Name + "가 http, https 주소가 아님")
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
