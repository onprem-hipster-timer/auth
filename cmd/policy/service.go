package main

import (
	"fmt"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/onprem-hipster-timer/auth/internal/policy"
)

// serviceLengths는 Kratos와 Hydra가 설정 스키마로 길이를 검사하는 비밀 값과 허용 길이(문자 수)다. 길이가 맞지 않으면
// Kratos, Hydra가 실행되지 않는다.
var serviceLengths = []struct {
	v     policy.EnvVar
	min   int
	exact bool // min자여야 한다
}{
	{policy.EnvVar{Name: "KRATOS_SECRETS_DEFAULT"}, 16, false},
	{policy.EnvVar{Name: "KRATOS_SECRETS_COOKIE"}, 16, false},
	{policy.EnvVar{Name: "KRATOS_SECRETS_CIPHER"}, 32, true},
	{policy.EnvVar{Name: "HYDRA_SECRETS_SYSTEM"}, 16, false},
}

// serviceURLs는 Kratos가 주소로 읽는 값이다(url.ParseRequestURI로 읽는다). 화면 주소는 deploy/compose.yaml이 비워 둔
// 경우의 기본값(AUTH_PUBLIC_URL/)을 넣어 전달한다. 주소가 아니면 Kratos가 실행되지 않는다.
var serviceURLs = []policy.EnvVar{
	{Name: "AUTH_PUBLIC_URL"},
	{Name: "KRATOS_LOGIN_UI_URL"},
	{Name: "KRATOS_REGISTRATION_UI_URL"},
	{Name: "KRATOS_VERIFICATION_UI_URL"},
	{Name: "KRATOS_RECOVERY_UI_URL"},
	{Name: "KRATOS_SETTINGS_UI_URL"},
	{Name: "KRATOS_ERROR_UI_URL"},
}

// serviceSMTPURI는 Kratos가 메일을 발송할 SMTP 서버 주소다. smtp:// 또는 smtps://로 시작하지 않으면 Kratos가 실행되지 않는다.
var serviceSMTPURI = policy.EnvVar{Name: "KRATOS_SMTP_URI"}

// serviceEnvVars는 config가 Kratos, Hydra 대신 검사하는 환경 변수다(checkServiceEnv).
var serviceEnvVars = func() []policy.EnvVar {
	var vars []policy.EnvVar
	for _, l := range serviceLengths {
		vars = append(vars, l.v)
	}
	return append(append(vars, serviceURLs...), serviceSMTPURI)
}()

// checkServiceEnv는 Kratos, Hydra가 실행되지 않는 값을 찾아 이유를 한 줄로 적은 오류를 반환한다. 비어 있는 값은 검사하지
// 않는다(deploy/compose.yaml이 필수 값을 요구한다). 오류에는 값을 넣지 않는다.
func checkServiceEnv() error {
	for _, l := range serviceLengths {
		value := l.v.Value()
		if value == "" {
			continue
		}
		n := utf8.RuneCountInString(value)
		switch {
		case l.exact && n != l.min:
			return fmt.Errorf("%s는 %d자여야 함(%d자)", l.v.Name, l.min, n)
		case n < l.min:
			return fmt.Errorf("%s는 %d자 이상이어야 함(%d자)", l.v.Name, l.min, n)
		}
	}
	for _, v := range serviceURLs {
		value := v.Value()
		if value == "" {
			continue
		}
		if _, err := url.ParseRequestURI(value); err != nil {
			return fmt.Errorf("%s가 주소가 아님: %q", v.Name, value)
		}
	}
	if value := serviceSMTPURI.Value(); value != "" &&
		!strings.HasPrefix(value, "smtp://") && !strings.HasPrefix(value, "smtps://") {
		return fmt.Errorf("%s가 smtp:// 또는 smtps://로 시작하지 않음", serviceSMTPURI.Name)
	}
	return nil
}
