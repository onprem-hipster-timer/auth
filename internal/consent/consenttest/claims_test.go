package consenttest

import (
	"encoding/json/v2"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/onprem-hipster-timer/auth/internal/consent"
)

// identity는 JSON 표현의 Kratos identity를 읽은 값이다.
func identity(t *testing.T, raw string) consent.Identity {
	t.Helper()
	var i consent.Identity
	if err := json.Unmarshal([]byte(raw), &i); err != nil {
		t.Fatal(err)
	}
	return i
}

func TestClaims(t *testing.T) {
	cases := []struct {
		name, identity string
		want           map[string]any
	}{
		{
			"인증을 마친 회원은 email_verified가 true이고 schema_id, email, name을 담는다",
			`{"schema_id":"default","traits":{"email":"Member@Example.com","name":"회원"},` +
				`"verifiable_addresses":[{"value":"member@example.com","via":"email","verified":true}]}`,
			map[string]any{"schema_id": "default", "email": "Member@Example.com", "email_verified": true, "name": "회원"},
		},
		{
			"인증하지 않은 회원은 email_verified가 false이고 name이 없으면 name을 넣지 않는다",
			`{"schema_id":"default","traits":{"email":"member@example.com"},` +
				`"verifiable_addresses":[{"value":"member@example.com","via":"email","verified":false}]}`,
			map[string]any{"schema_id": "default", "email": "member@example.com", "email_verified": false},
		},
		{
			"인증을 마친 주소가 traits.email과 다르면 email_verified는 false다",
			`{"schema_id":"default","traits":{"email":"new@example.com"},` +
				`"verifiable_addresses":[{"value":"old@example.com","via":"email","verified":true}]}`,
			map[string]any{"schema_id": "default", "email": "new@example.com", "email_verified": false},
		},
		{
			"게스트는 email이 없고 email_verified는 false다(handle 주소가 인증된 주소여도)",
			`{"schema_id":"guest","traits":{"handle":"g1@guest.invalid","name":"민수"},` +
				`"verifiable_addresses":[{"value":"g1@guest.invalid","via":"email","verified":true}]}`,
			map[string]any{"schema_id": "guest", "email_verified": false, "name": "민수"},
		},
		{
			"traits.email이 null이면 email을 넣지 않는다",
			`{"schema_id":"default","traits":{"email":null}}`,
			map[string]any{"schema_id": "default", "email_verified": false},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := consent.Claims(identity(t, c.identity)); !maps.Equal(got, c.want) {
				t.Fatalf("클레임 %v", got)
			}
		})
	}
	t.Run("클레임 이름은 ClaimNames 안에 있다", func(t *testing.T) {
		got := consent.Claims(identity(t, `{"schema_id":"default","traits":{"email":"a@example.com","name":"a"}}`))
		for name := range got {
			if !slices.Contains(consent.ClaimNames, name) {
				t.Fatalf("%s가 ClaimNames에 없음", name)
			}
		}
		if len(got) != len(consent.ClaimNames) {
			t.Fatalf("클레임 %v", got)
		}
	})
}

func TestUIURLFromEnv(t *testing.T) {
	for _, value := range []string{"", "https://app.example.com/consent?lang=ko", "http://127.0.0.1:3000/consent"} {
		t.Run("CONSENT_UI_URL="+value+"이면 그 값을 반환한다", func(t *testing.T) {
			t.Setenv("CONSENT_UI_URL", value)
			if got, err := consent.UIURLFromEnv(); err != nil || got != value {
				t.Fatalf("%q %v", got, err)
			}
		})
	}
	for _, value := range []string{"/consent", "ftp://app.example.com/consent", "https://", "app.example.com/consent"} {
		t.Run("CONSENT_UI_URL="+value+"이면 이름과 값을 담은 오류를 반환한다", func(t *testing.T) {
			t.Setenv("CONSENT_UI_URL", value)
			_, err := consent.UIURLFromEnv()
			if err == nil || err.Error() != `CONSENT_UI_URL가 http, https 주소가 아님: "`+value+`"` {
				t.Fatalf("오류 %v", err)
			}
		})
	}
}

func TestHydraAllowedTopLevelClaims(t *testing.T) {
	t.Run("deploy/hydra/hydra.yml은 ClaimNames를 순서대로 액세스 토큰의 최상위 클레임으로 허용한다", func(t *testing.T) {
		hydraYML, err := os.ReadFile("../../../deploy/hydra/hydra.yml")
		if err != nil {
			t.Fatal(err)
		}
		want := "oauth2:\n  allowed_top_level_claims:\n"
		for _, name := range consent.ClaimNames {
			want += "    - " + name + "\n"
		}
		if !strings.Contains(string(hydraYML), want) {
			t.Fatalf("hydra.yml에 다음 목록이 없음:\n%s", want)
		}
	})
}
