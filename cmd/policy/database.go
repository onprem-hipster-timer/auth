package main

import (
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"unicode"

	"github.com/onprem-hipster-timer/auth/internal/config/envvar"
)

// Kratos와 Hydra의 데이터베이스. deploy/compose.yaml이 DATABASE_URL/데이터베이스 이름?DATABASE_OPTIONS로 두 서비스의 DSN을 만들고,
// 서비스별 계정(databaseAccounts)이 있으면 쿼리 문자열 끝에 붙인다. Kratos와 Hydra는 한 데이터베이스를 함께 쓰면 마이그레이션이 실패하므로 이름이
// 달라야 한다.
var (
	databaseURL     = envvar.Var{Name: "DATABASE_URL"}
	databaseOptions = envvar.Var{Name: "DATABASE_OPTIONS"}
	kratosDatabase  = envvar.Var{Name: "KRATOS_DATABASE", Default: "kratos"}
	hydraDatabase   = envvar.Var{Name: "HYDRA_DATABASE", Default: "hydra"}
)

// databaseEnvVars는 checkDatabase가 읽는 환경 변수다.
var databaseEnvVars = slices.Concat(
	[]envvar.Var{databaseURL, databaseOptions, kratosDatabase, hydraDatabase}, databaseAccounts,
)

// checkDatabase는 두 서비스의 DSN을 만들 수 없는 값을 찾아 이유를 한 줄로 적은 오류를 반환한다. DATABASE_URL과
// DATABASE_OPTIONS는 계정 정보를 담으므로 오류에 값을 넣지 않는다. DATABASE_URL이 비어 있으면 주소는 검사하지 않는다
// (deploy/compose.yaml이 요구한다).
func checkDatabase() error {
	base, err := checkDatabaseURL(databaseURL.Value())
	if err != nil {
		return err
	}
	options, err := checkDatabaseOptions(databaseOptions.Value())
	if err != nil {
		return err
	}
	if err := checkDatabaseAccounts(base, options); err != nil {
		return err
	}
	kratos, hydra := kratosDatabase.Value(), hydraDatabase.Value()
	for _, c := range []struct{ name, value string }{{kratosDatabase.Name, kratos}, {hydraDatabase.Name, hydra}} {
		switch {
		case c.value == "":
			return errors.New(c.name + "가 비어 있음")
		case strings.ContainsFunc(c.value, unsafeInName):
			return fmt.Errorf("%s에 데이터베이스 이름으로 쓸 수 없는 문자(/, ?, #, %%, \\, 공백, 제어 문자)가 있음", c.name)
		}
	}
	if strings.EqualFold(kratos, hydra) {
		return fmt.Errorf("%s와 %s가 같음: Kratos와 Hydra는 서로 다른 데이터베이스를 써야 함", kratosDatabase.Name, hydraDatabase.Name)
	}
	return nil
}

// checkDatabaseURL은 raw가 데이터베이스 이름, 쿼리 문자열, 프래그먼트 없이 스킴과 호스트만 있는 주소인지 확인하고 읽은 주소를
// 반환한다. raw가 비어 있으면 nil이다.
func checkDatabaseURL(raw string) (*url.URL, error) {
	if raw == "" {
		return nil, nil
	}
	name := databaseURL.Name
	// url.Parse의 오류는 주소를 담으므로 쓰지 않는다
	u, err := url.Parse(raw)
	switch {
	case err != nil:
		return nil, errors.New(name + "를 주소로 읽을 수 없음")
	case u.Scheme == "" || u.Host == "":
		return nil, errors.New(name + "에 스킴과 호스트가 있어야 함(예: postgres://user:password@host:5432)")
	case u.Path != "" || u.RawPath != "":
		return nil, fmt.Errorf("%s에 데이터베이스 이름(경로)이 있음: 이름은 %s, %s로 지정함", name, kratosDatabase.Name, hydraDatabase.Name)
	case u.RawQuery != "" || u.ForceQuery:
		return nil, fmt.Errorf("%s에 쿼리 문자열이 있음: 연결 옵션은 %s로 지정함", name, databaseOptions.Name)
	case u.Fragment != "" || strings.Contains(raw, "#"):
		return nil, errors.New(name + "에 프래그먼트(#)가 있음")
	}
	return u, nil
}

// checkDatabaseOptions는 raw가 ? 없이 적은 쿼리 문자열인지 확인하고 읽은 값을 반환한다.
func checkDatabaseOptions(raw string) (url.Values, error) {
	name := databaseOptions.Name
	switch {
	case raw == "":
		return url.Values{}, nil
	case strings.HasPrefix(raw, "?"):
		return nil, errors.New(name + "는 앞에 ?를 붙이지 않음(예: sslmode=require)")
	case strings.ContainsFunc(raw, func(r rune) bool { return r == '#' || unicode.IsSpace(r) || unicode.IsControl(r) }):
		return nil, errors.New(name + "에 쿼리 문자열로 쓸 수 없는 문자(#, 공백, 제어 문자)가 있음")
	}
	options, err := url.ParseQuery(raw)
	if err != nil {
		return nil, errors.New(name + "를 쿼리 문자열로 읽을 수 없음")
	}
	return options, nil
}

// unsafeInName은 r이 DSN의 경로 한 단계에 그대로 넣으면 주소의 구조나 이름을 바꾸는 문자인지 답한다.
func unsafeInName(r rune) bool {
	return strings.ContainsRune("/?#%\\", r) || unicode.IsSpace(r) || unicode.IsControl(r)
}
