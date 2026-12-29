package consent_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/consent"
)

func TestUIURLFromEnv(t *testing.T) {
	for _, value := range []string{"", "https://app.example.com/consent?lang=ko", "http://127.0.0.1:3000/consent"} {
		t.Run("CONSENT_UI_URL="+value+"이면 그 값을 반환한다", func(t *testing.T) {
			t.Setenv("CONSENT_UI_URL", value)
			got, err := consent.UIURLFromEnv()
			require.NoError(t, err)
			require.Equal(t, value, got)
		})
	}
	for _, value := range []string{"/consent", "ftp://app.example.com/consent", "https://", "app.example.com/consent"} {
		t.Run("CONSENT_UI_URL="+value+"이면 이름과 값을 담은 오류를 반환한다", func(t *testing.T) {
			t.Setenv("CONSENT_UI_URL", value)
			_, err := consent.UIURLFromEnv()
			require.Error(t, err)
			require.Equal(t, "CONSENT_UI_URL가 http, https 주소가 아님", err.Error())
		})
	}
}

func TestSecondFactorExemptFromEnv(t *testing.T) {
	const first, second = "0b5a8f0e-3c1d-4e7a-9f26-5d8c7b6a4e31", "f81d4fae-7dec-41d0-a765-00a0c91e6bf6"
	for _, c := range []struct {
		name, value string
		want        []string
	}{
		{"값이 없으면 identity가 없다", "", nil},
		{"id 하나를 읽는다", first, []string{first}},
		{"쉼표로 나눈 id를 모두 읽는다", first + "," + second, []string{first, second}},
		{"id 앞뒤의 공백을 뺀다", " " + first + " , " + second + "\t", []string{first, second}},
		{"대문자로 적은 id는 소문자로 읽는다", strings.ToUpper(second), []string{second}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv("SECOND_FACTOR_EXEMPT_IDENTITIES", c.value)
			got, err := consent.SecondFactorExemptFromEnv()
			require.NoError(t, err)
			require.Equal(t, c.want, got)
		})
	}
	for _, c := range []struct{ name, value, item string }{
		{"쉼표로 끝나면", first + ",", ""},
		{"쉼표가 이어지면", first + ",," + second, ""},
		{"공백만 있으면", " ", ""},
		{"UUID가 아닌 항목이 있으면", first + ",me@example.com", "me@example.com"},
		{"한 글자가 모자란 id가 있으면", first[1:], first[1:]},
		{"쉼표 대신 공백으로 나누면", first + " " + second, first + " " + second},
	} {
		t.Run(c.name+" 이름과 항목을 담은 오류를 반환한다", func(t *testing.T) {
			t.Setenv("SECOND_FACTOR_EXEMPT_IDENTITIES", c.value)
			got, err := consent.SecondFactorExemptFromEnv()
			require.EqualError(t, err, `SECOND_FACTOR_EXEMPT_IDENTITIES의 항목 "`+c.item+`"가 UUID가 아님`)
			require.Nil(t, got)
		})
	}
}
