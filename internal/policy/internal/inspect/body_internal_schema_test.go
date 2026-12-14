package inspect

import (
	"encoding/json/v2"
	"os"
	"regexp"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// schemaPattern은 deploy/kratos의 identity schema 파일 file에서 traits.trait의 pattern이다.
func schemaPattern(t *testing.T, file, trait string) *regexp.Regexp {
	t.Helper()
	data, err := os.ReadFile("../../../../deploy/kratos/" + file)
	require.NoError(t, err)
	var schema struct {
		Properties struct {
			Traits struct {
				Properties map[string]struct {
					Pattern string `json:"pattern"`
				} `json:"properties"`
			} `json:"traits"`
		} `json:"properties"`
	}
	require.NoError(t, json.Unmarshal(data, &schema))
	pattern := schema.Properties.Traits.Properties[trait].Pattern
	require.NotEmpty(t, pattern, "%s의 traits.%s pattern", file, trait)
	return regexp.MustCompile(pattern)
}

// schemaSamples는 식별자 문자 단계가 받는 ASCII 문자 모두와 받지 않는 문자의 예다.
func schemaSamples() []string {
	var out []string
	for b := range 0x80 {
		out = append(out, string(rune(b)))
	}
	return append(out, "\u0080", "é", "한", " ", " ", "\U0001F600", "\U0010FFFF")
}

func TestIdentitySchemaASCII(t *testing.T) {
	member := schemaPattern(t, "identity.schema.json", "email")
	guest := schemaPattern(t, "guest.schema.json", "handle")
	for _, s := range schemaSamples() {
		t.Run("회원 email pattern과 식별자 문자 단계는 문자 "+strconv.QuoteToASCII(s)+"에 같은 답을 한다", func(t *testing.T) {
			assert.Equal(t, IsASCII(s), member.MatchString("a"+s+"b@example.com"))
		})
		t.Run("게스트 handle pattern은 @와 공백 문자 밖에서 문자 "+strconv.QuoteToASCII(s)+"에 식별자 문자 단계와 같은 답을 한다", func(t *testing.T) {
			want := IsASCII(s) && s != "@" && !regexp.MustCompile(`\s`).MatchString(s)
			assert.Equal(t, want, guest.MatchString("a"+s+"b@"+GuestHandleDomain))
		})
	}
}
