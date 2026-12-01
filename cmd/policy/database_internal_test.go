package main

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// 계정 정보를 담은 주소와 옵션. 오류 문구에 이 값이 없어야 한다.
const (
	secretURL     = "postgres://user:s3cret-pw@db.internal:5432"
	secretOptions = "sslmode=require&password=s3cret-pw"
)

func setDatabaseEnv(t *testing.T, change map[string]string) {
	t.Helper()
	for k, v := range map[string]string{
		"DATABASE_URL": secretURL, "DATABASE_OPTIONS": "", "KRATOS_DATABASE": "kratos", "HYDRA_DATABASE": "hydra",
		"KRATOS_DATABASE_USER": "", "KRATOS_DATABASE_PASSWORD": "", "HYDRA_DATABASE_USER": "", "HYDRA_DATABASE_PASSWORD": "",
	} {
		t.Setenv(k, v)
	}
	for k, v := range change {
		t.Setenv(k, v)
	}
}

func TestCheckDatabaseAccepts(t *testing.T) {
	for name, change := range map[string]map[string]string{
		"기본 이름과 빈 옵션":         nil,
		"연결 옵션":               {"DATABASE_OPTIONS": secretOptions},
		"다른 이름":               {"KRATOS_DATABASE": "auth_kratos", "HYDRA_DATABASE": "auth-hydra.v1"},
		"포트와 계정이 없는 주소":       {"DATABASE_URL": "postgres://db"},
		"퍼센트 인코딩한 비밀번호의 주소":   {"DATABASE_URL": "postgres://user:p%2Fw%40x@db:5432"},
		"DATABASE_URL이 비어 있음": {"DATABASE_URL": ""},
	} {
		t.Run(name+"이면 오류가 없다", func(t *testing.T) {
			setDatabaseEnv(t, change)
			require.NoError(t, checkDatabase())
		})
	}
}

func TestCheckDatabaseRefuses(t *testing.T) {
	for _, c := range []struct {
		name, variable, value, want string
	}{
		{"주소가 아님", "DATABASE_URL", "postgres://user:pw@db:5432:x:%zz", "DATABASE_URL를 주소로 읽을 수 없음"},
		{"스킴이 없음", "DATABASE_URL", "user:s3cret-pw@db:5432", "DATABASE_URL에 스킴과 호스트가 있어야 함(예: postgres://user:password@host:5432)"},
		{"호스트가 없음", "DATABASE_URL", "postgres:///kratos", "DATABASE_URL에 스킴과 호스트가 있어야 함(예: postgres://user:password@host:5432)"},
		{"데이터베이스 이름이 있음", "DATABASE_URL", secretURL + "/kratos", "DATABASE_URL에 데이터베이스 이름(경로)이 있음: 이름은 KRATOS_DATABASE, HYDRA_DATABASE로 지정함"},
		{"끝에 슬래시가 있음", "DATABASE_URL", secretURL + "/", "DATABASE_URL에 데이터베이스 이름(경로)이 있음: 이름은 KRATOS_DATABASE, HYDRA_DATABASE로 지정함"},
		{"쿼리 문자열이 있음", "DATABASE_URL", secretURL + "?sslmode=disable", "DATABASE_URL에 쿼리 문자열이 있음: 연결 옵션은 DATABASE_OPTIONS로 지정함"},
		{"빈 쿼리 문자열이 있음", "DATABASE_URL", secretURL + "?", "DATABASE_URL에 쿼리 문자열이 있음: 연결 옵션은 DATABASE_OPTIONS로 지정함"},
		{"프래그먼트가 있음", "DATABASE_URL", secretURL + "#x", "DATABASE_URL에 프래그먼트(#)가 있음"},
		{"빈 프래그먼트가 있음", "DATABASE_URL", secretURL + "#", "DATABASE_URL에 프래그먼트(#)가 있음"},
		{"옵션이 ?로 시작함", "DATABASE_OPTIONS", "?" + secretOptions, "DATABASE_OPTIONS는 앞에 ?를 붙이지 않음(예: sslmode=require)"},
		{"옵션에 #이 있음", "DATABASE_OPTIONS", secretOptions + "#x", "DATABASE_OPTIONS에 쿼리 문자열로 쓸 수 없는 문자(#, 공백, 제어 문자)가 있음"},
		{"옵션에 공백이 있음", "DATABASE_OPTIONS", "sslmode=require password=s3cret-pw", "DATABASE_OPTIONS에 쿼리 문자열로 쓸 수 없는 문자(#, 공백, 제어 문자)가 있음"},
		{"옵션을 쿼리 문자열로 읽을 수 없음", "DATABASE_OPTIONS", "password=s3cret-pw%zz", "DATABASE_OPTIONS를 쿼리 문자열로 읽을 수 없음"},
		{"옵션에 세미콜론이 있음", "DATABASE_OPTIONS", "sslmode=require;password=s3cret-pw", "DATABASE_OPTIONS를 쿼리 문자열로 읽을 수 없음"},
		{"Kratos 이름이 비어 있음", "KRATOS_DATABASE", "", "KRATOS_DATABASE가 비어 있음"},
		{"Hydra 이름이 비어 있음", "HYDRA_DATABASE", "", "HYDRA_DATABASE가 비어 있음"},
	} {
		t.Run(c.name+"이면 값을 담지 않은 이유를 반환한다", func(t *testing.T) {
			setDatabaseEnv(t, map[string]string{c.variable: c.value})
			err := checkDatabase()
			require.EqualError(t, err, c.want)
			require.NotContains(t, err.Error(), "s3cret")
		})
	}
}

func TestCheckDatabaseNames(t *testing.T) {
	const unsafe = "KRATOS_DATABASE에 데이터베이스 이름으로 쓸 수 없는 문자(/, ?, #, %, \\, 공백, 제어 문자)가 있음"
	for _, name := range []string{"kratos/x", "kratos?x=1", "kratos#x", "kratos%2Fx", `kratos\x`, "kra tos", "kratos\n", "kratos\t"} {
		t.Run("Kratos 이름이 "+name+"이면 거절한다", func(t *testing.T) {
			setDatabaseEnv(t, map[string]string{"KRATOS_DATABASE": name})
			require.EqualError(t, checkDatabase(), unsafe)
		})
	}
	for name, names := range map[string][2]string{
		"두 이름이 같으면":            {"auth", "auth"},
		"두 이름이 대소문자만 다르면":      {"Auth", "auth"},
		"Hydra 이름을 kratos로 두면": {"kratos", "kratos"},
	} {
		t.Run(name+" 거절한다", func(t *testing.T) {
			setDatabaseEnv(t, map[string]string{"KRATOS_DATABASE": names[0], "HYDRA_DATABASE": names[1]})
			require.EqualError(t, checkDatabase(), "KRATOS_DATABASE와 HYDRA_DATABASE가 같음: Kratos와 Hydra는 서로 다른 데이터베이스를 써야 함")
		})
	}
	t.Run("이름 변수가 없으면 기본값 kratos와 hydra를 쓴다", func(t *testing.T) {
		require.NoError(t, checkDatabase())
		require.Equal(t, "kratos", kratosDatabase.Value())
		require.Equal(t, "hydra", hydraDatabase.Value())
	})
}
