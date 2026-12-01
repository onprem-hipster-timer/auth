package main

import (
	"errors"
	"net/url"
	"strings"
	"unicode"

	"github.com/onprem-hipster-timer/auth/internal/config/envvar"
)

// 서비스마다 따로 지정하는 데이터베이스 계정. deploy/compose.yaml이 DSN의 쿼리 문자열에 user=사용자&password=비밀번호로 붙이므로
// 값은 쿼리 문자열 값으로 퍼센트 인코딩해 적는다. Kratos와 Hydra는 쿼리 문자열의 user, password로 접속한다.
var (
	kratosDatabaseUser     = envvar.Var{Name: "KRATOS_DATABASE_USER"}
	kratosDatabasePassword = envvar.Var{Name: "KRATOS_DATABASE_PASSWORD"}
	hydraDatabaseUser      = envvar.Var{Name: "HYDRA_DATABASE_USER"}
	hydraDatabasePassword  = envvar.Var{Name: "HYDRA_DATABASE_PASSWORD"}
)

// databaseAccounts는 서비스마다 계정을 지정하는 변수다. 모두 비어 있거나 모두 값이 있어야 한다.
var databaseAccounts = []envvar.Var{
	kratosDatabaseUser, kratosDatabasePassword, hydraDatabaseUser, hydraDatabasePassword,
}

// checkDatabaseAccounts는 계정을 지정하는 곳이 한 곳인지와 서비스별 계정 값이 쿼리 문자열 값인지 확인한다. 서비스별 계정을
// 지정하면 DATABASE_URL과 DATABASE_OPTIONS에는 계정을 넣지 않는다. 오류에는 값을 넣지 않는다.
func checkDatabaseAccounts(base *url.URL, options url.Values) error {
	set := 0
	for _, v := range databaseAccounts {
		if v.Value() != "" {
			set++
		}
	}
	switch {
	case set == 0:
		return nil
	case set != len(databaseAccounts):
		return errors.New(names(databaseAccounts) + "는 모두 지정하거나 모두 비워야 함")
	case base != nil && base.User != nil:
		return errors.New(databaseURL.Name + "에 계정이 있음: 서비스별 계정(" + names(databaseAccounts) + ")을 쓰면 주소에 계정을 넣지 않음")
	case options.Has("user") || options.Has("password"):
		return errors.New(databaseOptions.Name + "에 user나 password가 있음: 서비스별 계정(" + names(databaseAccounts) +
			")을 쓰면 옵션에 계정을 넣지 않음")
	}
	for _, v := range databaseAccounts {
		if err := checkQueryValue(v.Name, v.Value()); err != nil {
			return err
		}
	}
	return nil
}

// checkQueryValue는 raw가 쿼리 문자열 값으로 그대로 붙일 수 있는 퍼센트 인코딩된 값인지 확인한다. +는 공백으로 읽히므로 받지 않는다.
func checkQueryValue(name, raw string) error {
	if strings.ContainsFunc(raw, func(r rune) bool {
		return strings.ContainsRune("&#+;", r) || unicode.IsSpace(r) || unicode.IsControl(r)
	}) {
		return errors.New(name + "에 퍼센트 인코딩하지 않은 문자(&, #, +, ;, 공백, 제어 문자)가 있음: %26, %23, %2B, %3B, %20처럼 적음")
	}
	if _, err := url.QueryUnescape(raw); err != nil {
		return errors.New(name + "의 퍼센트 인코딩(%와 16진수 두 자리)을 읽을 수 없음")
	}
	return nil
}

func names(vars []envvar.Var) string {
	out := make([]string, 0, len(vars))
	for _, v := range vars {
		out = append(out, v.Name)
	}
	return strings.Join(out, ", ")
}
