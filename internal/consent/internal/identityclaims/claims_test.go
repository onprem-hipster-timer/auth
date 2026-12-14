package identityclaims_test

import (
	"encoding/json/v2"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/consent/internal/identityclaims"
	"github.com/onprem-hipster-timer/auth/internal/ory/kratosapi"
)

// identity는 JSON 표현의 Kratos identity를 읽은 값이다.
func identity(t *testing.T, raw string) *kratosapi.Identity {
	t.Helper()
	var i kratosapi.Identity
	require.NoError(t, json.Unmarshal([]byte(raw), &i))
	return &i
}

func TestOf(t *testing.T) {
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
			require.Equal(t, c.want, identityclaims.Of(identity(t, c.identity)))
		})
	}
	t.Run("클레임 이름은 Names 안에 있다", func(t *testing.T) {
		got := identityclaims.Of(identity(t, `{"schema_id":"default","traits":{"email":"a@example.com","name":"a"}}`))
		for name := range got {
			require.Contains(t, identityclaims.Names, name)
		}
		require.Len(t, got, len(identityclaims.Names))
	})
}
