package consent_test

import (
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
			require.Equal(t, `CONSENT_UI_URL가 http, https 주소가 아님: "`+value+`"`, err.Error())
		})
	}
}
