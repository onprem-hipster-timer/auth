package main

import (
	"maps"
	"testing"

	"github.com/stretchr/testify/require"
)

// accounts는 Kratos와 Hydra에 서비스별 계정을 주는 값이다. 주소에는 계정이 없다.
func accounts(change map[string]string) map[string]string {
	out := map[string]string{
		"DATABASE_URL":         "postgres://db.internal:5432",
		"KRATOS_DATABASE_USER": "kratos_role", "KRATOS_DATABASE_PASSWORD": "s3cret-k",
		"HYDRA_DATABASE_USER": "hydra_role", "HYDRA_DATABASE_PASSWORD": "s3cret-h",
	}
	maps.Copy(out, change)
	return out
}

func TestCheckDatabaseAccountsAccepts(t *testing.T) {
	for name, change := range map[string]map[string]string{
		"서비스별 계정": accounts(nil),
		"서비스별 계정과 계정이 없는 연결 옵션":         accounts(map[string]string{"DATABASE_OPTIONS": "sslmode=require"}),
		"두 서비스가 같은 사용자":                 accounts(map[string]string{"HYDRA_DATABASE_USER": "kratos_role", "HYDRA_DATABASE_PASSWORD": "s3cret-k"}),
		"퍼센트 인코딩한 @ : / ? # % 공백의 비밀번호": accounts(map[string]string{"HYDRA_DATABASE_PASSWORD": "s3cret%40%3A%2F%3F%23%25%20x"}),
		"인코딩하지 않아도 되는 @ : / ? = 의 비밀번호": accounts(map[string]string{"KRATOS_DATABASE_PASSWORD": "s3cret@:/?=x"}),
		"주소의 계정을 함께 쓰는 지금의 형태":          {"DATABASE_URL": secretURL},
		"주소에 계정 없이 옵션에 계정을 적은 형태":       {"DATABASE_URL": "postgres://db:5432", "DATABASE_OPTIONS": "user=u&password=s3cret-pw"},
	} {
		t.Run(name+"이면 오류가 없다", func(t *testing.T) {
			setDatabaseEnv(t, change)
			require.NoError(t, checkDatabase())
		})
	}
}

func TestCheckDatabaseAccountsRefuses(t *testing.T) {
	const all = "KRATOS_DATABASE_USER, KRATOS_DATABASE_PASSWORD, HYDRA_DATABASE_USER, HYDRA_DATABASE_PASSWORD"
	const unencoded = "에 퍼센트 인코딩하지 않은 문자(&, #, +, ;, 공백, 제어 문자)가 있음: %26, %23, %2B, %3B, %20처럼 적음"
	for _, c := range []struct {
		name   string
		change map[string]string
		want   string
	}{
		{"Kratos 비밀번호만 비어 있음", accounts(map[string]string{"KRATOS_DATABASE_PASSWORD": ""}), all + "는 모두 지정하거나 모두 비워야 함"},
		{"Hydra 사용자만 비어 있음", accounts(map[string]string{"HYDRA_DATABASE_USER": ""}), all + "는 모두 지정하거나 모두 비워야 함"},
		{"Kratos 계정만 있음", accounts(map[string]string{"HYDRA_DATABASE_USER": "", "HYDRA_DATABASE_PASSWORD": ""}), all + "는 모두 지정하거나 모두 비워야 함"},
		{"주소에도 계정이 있음", accounts(map[string]string{"DATABASE_URL": secretURL}),
			"DATABASE_URL에 계정이 있음: 서비스별 계정(" + all + ")을 쓰면 주소에 계정을 넣지 않음"},
		{"주소에 사용자만 있음", accounts(map[string]string{"DATABASE_URL": "postgres://user@db:5432"}),
			"DATABASE_URL에 계정이 있음: 서비스별 계정(" + all + ")을 쓰면 주소에 계정을 넣지 않음"},
		{"옵션에 password가 있음", accounts(map[string]string{"DATABASE_OPTIONS": "sslmode=require&password=s3cret-pw"}),
			"DATABASE_OPTIONS에 user나 password가 있음: 서비스별 계정(" + all + ")을 쓰면 옵션에 계정을 넣지 않음"},
		{"옵션에 user가 있음", accounts(map[string]string{"DATABASE_OPTIONS": "user=s3cret-u"}),
			"DATABASE_OPTIONS에 user나 password가 있음: 서비스별 계정(" + all + ")을 쓰면 옵션에 계정을 넣지 않음"},
		{"비밀번호에 &가 있음", accounts(map[string]string{"KRATOS_DATABASE_PASSWORD": "s3cret&x"}), "KRATOS_DATABASE_PASSWORD" + unencoded},
		{"비밀번호에 #가 있음", accounts(map[string]string{"HYDRA_DATABASE_PASSWORD": "s3cret#x"}), "HYDRA_DATABASE_PASSWORD" + unencoded},
		{"비밀번호에 +가 있음", accounts(map[string]string{"HYDRA_DATABASE_PASSWORD": "s3cret+x"}), "HYDRA_DATABASE_PASSWORD" + unencoded},
		{"비밀번호에 ;가 있음", accounts(map[string]string{"HYDRA_DATABASE_PASSWORD": "s3cret;x"}), "HYDRA_DATABASE_PASSWORD" + unencoded},
		{"비밀번호에 공백이 있음", accounts(map[string]string{"HYDRA_DATABASE_PASSWORD": "s3cret x"}), "HYDRA_DATABASE_PASSWORD" + unencoded},
		{"사용자에 줄바꿈이 있음", accounts(map[string]string{"KRATOS_DATABASE_USER": "s3cret\nx"}), "KRATOS_DATABASE_USER" + unencoded},
		{"비밀번호의 %가 인코딩이 아님", accounts(map[string]string{"KRATOS_DATABASE_PASSWORD": "s3cret%zz"}),
			"KRATOS_DATABASE_PASSWORD의 퍼센트 인코딩(%와 16진수 두 자리)을 읽을 수 없음"},
		{"비밀번호 끝에 % 하나가 있음", accounts(map[string]string{"HYDRA_DATABASE_PASSWORD": "s3cret%"}),
			"HYDRA_DATABASE_PASSWORD의 퍼센트 인코딩(%와 16진수 두 자리)을 읽을 수 없음"},
	} {
		t.Run(c.name+"이면 값을 담지 않은 이유를 반환한다", func(t *testing.T) {
			setDatabaseEnv(t, c.change)
			err := checkDatabase()
			require.EqualError(t, err, c.want)
			require.NotContains(t, err.Error(), "s3cret")
		})
	}
}
