package main

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/onprem-hipster-timer/auth/cmd/policy/internal/database"
	"github.com/onprem-hipster-timer/auth/internal/config/envvar"
)

// Kratos와 Hydra가 읽는 값. deploy/compose.yaml의 kratos, hydra 서비스 environment와 config가 쓰는 환경 파일(composeEnvironment)이
// 이 값으로 만든다.
var (
	authPublicURL        = envvar.Var{Name: "AUTH_PUBLIC_URL"}
	kratosSecretsDefault = envvar.Var{Name: "KRATOS_SECRETS_DEFAULT"}
	kratosSecretsCookie  = envvar.Var{Name: "KRATOS_SECRETS_COOKIE"}
	kratosSecretsCipher  = envvar.Var{Name: "KRATOS_SECRETS_CIPHER"}
	hydraSecretsSystem   = envvar.Var{Name: "HYDRA_SECRETS_SYSTEM"}
	accessTokenTTL       = envvar.Var{Name: "ACCESS_TOKEN_TTL", Default: "10m"}
	refreshTokenTTL      = envvar.Var{Name: "REFRESH_TOKEN_TTL", Default: "720h"}
)

// requiredEnvVars는 비어 있으면 Kratos나 Hydra가 실행되지 않는 값이다. deploy/compose.yaml도 ${이름:?}로 요구한다.
var requiredEnvVars = []envvar.Var{
	authPublicURL, databaseURL, kratosSecretsDefault, kratosSecretsCookie, kratosSecretsCipher, hydraSecretsSystem,
	serviceSMTPURI,
}

// serviceLengths는 Kratos와 Hydra가 설정 스키마로 길이를 검사하는 비밀 값과 허용 길이(문자 수)다. 길이가 맞지 않으면
// Kratos, Hydra가 실행되지 않는다.
var serviceLengths = []struct {
	v     envvar.Var
	min   int
	exact bool // min자여야 한다
}{
	{kratosSecretsDefault, 16, false},
	{kratosSecretsCookie, 16, false},
	{kratosSecretsCipher, 32, true},
	{hydraSecretsSystem, 16, false},
}

// kratosUIURLs는 Kratos 플로우의 화면 주소다. 비어 있으면 AUTH_PUBLIC_URL/이다. 이름의 KRATOS_와 _UI_URL 사이가 플로우 이름이다.
var kratosUIURLs = []envvar.Var{
	{Name: "KRATOS_LOGIN_UI_URL"},
	{Name: "KRATOS_REGISTRATION_UI_URL"},
	{Name: "KRATOS_VERIFICATION_UI_URL"},
	{Name: "KRATOS_RECOVERY_UI_URL"},
	{Name: "KRATOS_SETTINGS_UI_URL"},
	{Name: "KRATOS_ERROR_UI_URL"},
}

// serviceURLs는 Kratos가 주소로 읽는 값이다(url.ParseRequestURI로 읽는다). 주소가 아니면 Kratos가 실행되지 않는다.
var serviceURLs = slices.Concat([]envvar.Var{authPublicURL}, kratosUIURLs)

// serviceSMTPURI는 Kratos가 메일을 발송할 SMTP 서버 주소다. smtp:// 또는 smtps://로 시작하지 않으면 Kratos가 실행되지 않는다.
var serviceSMTPURI = envvar.Var{Name: "KRATOS_SMTP_URI"}

// serviceDurations는 Hydra가 토큰의 유효 시간으로 읽는 값이다. Hydra의 설정 스키마가 허용하는 기간 형식(10m, 1h30m처럼 정수와
// 단위 ns, us, ms, s, m, h의 반복)이 아니면 Hydra가 실행되지 않는다. 0 이하의 값도 받지 않는다.
var serviceDurations = []envvar.Var{accessTokenTTL, refreshTokenTTL}

// hydraDuration은 Hydra 설정 스키마의 기간 형식이다.
var hydraDuration = regexp.MustCompile(`^(\d+(ns|us|ms|s|m|h))+$`)

// serviceEnvVars는 config가 Kratos, Hydra 대신 검사하는 환경 변수다(checkServiceEnv).
var serviceEnvVars = func() []envvar.Var {
	var vars []envvar.Var
	for _, l := range serviceLengths {
		vars = append(vars, l.v)
	}
	return slices.Concat(vars, serviceURLs, []envvar.Var{serviceSMTPURI}, serviceDurations, database.EnvVars)
}()

// checkServiceEnv는 Kratos, Hydra가 실행되지 않는 값과 데이터베이스 설정(database.Check)을 찾아 이유를 한 줄로 적은 오류를
// 반환한다. 필수 값(requiredEnvVars) 밖의 비어 있는 값은 검사하지 않는다. 오류에는 값을 넣지 않는다.
func checkServiceEnv() error {
	for _, v := range requiredEnvVars {
		if v.Value() == "" {
			return errors.New(v.Name + " 값이 필요함")
		}
	}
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
			return errors.New(v.Name + "가 주소가 아님")
		}
	}
	if value := serviceSMTPURI.Value(); value != "" &&
		!strings.HasPrefix(value, "smtp://") && !strings.HasPrefix(value, "smtps://") {
		return fmt.Errorf("%s가 smtp:// 또는 smtps://로 시작하지 않음", serviceSMTPURI.Name)
	}
	if err := checkDurations(); err != nil {
		return err
	}
	return database.Check()
}

// checkDurations는 serviceDurations 중 Hydra가 실행되지 않거나 0 이하인 값을 찾아 이유를 한 줄로 적은 오류를 반환한다.
func checkDurations() error {
	for _, v := range serviceDurations {
		value := v.Value()
		d, err := time.ParseDuration(value)
		if !hydraDuration.MatchString(value) || err != nil {
			return fmt.Errorf("%s가 기간이 아님(예: 10m, 720h): %q", v.Name, value)
		}
		if d <= 0 {
			return fmt.Errorf("%s는 0보다 길어야 함: %q", v.Name, value)
		}
	}
	return nil
}
