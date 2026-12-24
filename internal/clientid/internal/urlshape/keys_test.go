package urlshape_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/clientid/internal/urlshape"
)

func TestCheckKeysURI(t *testing.T) {
	for _, uri := range []string{
		"https://keys.example.com/jwks.json",
		"https://keys.example.com/jwks?tenant=abc",
		"https://keys.example.com:8443/jwks.json",
		"https://keys.example.com/",
		"https://keys.example.com",
		"https://a.b.c.d.keys.example.com/jwks.json",
		"https://Keys.Example.com/jwks.json",
	} {
		t.Run("jwks_uri "+uri+"는 받는다", func(t *testing.T) {
			require.NoError(t, urlshape.CheckKeysURI(uri))
		})
	}
	for name, uri := range map[string]string{
		"빈 주소":             "",
		"http 주소":          "http://keys.example.com/jwks.json",
		"사용자 정보가 있는 주소":    "https://user@keys.example.com/jwks.json",
		"프래그먼트가 있는 주소":     "https://keys.example.com/jwks.json#a",
		"공백이 있는 주소":        "https://keys.example.com/jwks json",
		"호스트가 없는 주소":       "https:///jwks.json",
		"포트가 0인 주소":        "https://keys.example.com:0/jwks.json",
		"포트가 빈 주소":         "https://keys.example.com:/jwks.json",
		"포트가 65535를 넘는 주소": "https://keys.example.com:65536/jwks.json",
		"IPv4 주소":          "https://127.0.0.1/jwks.json",
		"포트가 있는 IPv4 주소":   "https://10.0.0.1:8443/jwks.json",
		"16진수 IPv4 주소":     "https://0x7f.0x1/jwks.json",
		"IPv6 주소":          "https://[::1]/jwks.json",
		"라벨이 하나인 호스트":      "https://hydra/jwks.json",
		"내부 이름":            "https://keys.internal/jwks.json",
		"대문자로 적은 내부 이름":    "https://keys.INTERNAL/jwks.json",
		"끝에 점이 있는 호스트":     "https://keys.example.com./jwks.json",
	} {
		t.Run("jwks_uri가 "+name+"이면 받지 않는다", func(t *testing.T) {
			require.Error(t, urlshape.CheckKeysURI(uri))
		})
	}
}
