package keyset_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"encoding/json/v2"
	"math/big"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/clientid/internal/keyset"
	"github.com/onprem-hipster-timer/auth/internal/ory/hydraapi"
)

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

// with는 key에 이름, 값 쌍 changes를 덮은 새 키다. 값이 nil이면 그 멤버를 뺀다.
func with(key map[string]any, changes ...any) map[string]any {
	out := map[string]any{}
	for name, value := range key {
		out[name] = value
	}
	for i := 0; i+1 < len(changes); i += 2 {
		name := changes[i].(string)
		if out[name] = changes[i+1]; changes[i+1] == nil {
			delete(out, name)
		}
	}
	return out
}

// rsaKey는 모듈러스가 bits비트인 RSA 키의 모양이다. 모듈러스는 소수의 곱이 아니다.
func rsaKey(kid string, bits uint) map[string]any {
	n := new(big.Int).Lsh(big.NewInt(1), bits-1)
	return map[string]any{"kty": "RSA", "kid": kid, "use": "sig", "alg": "RS256", "n": b64(n.SetBit(n, 0, 1).Bytes()), "e": "AQAB"}
}

// ecKey는 curve의 새 EC 공개 키다.
func ecKey(t *testing.T, kid, crv string, curve elliptic.Curve) map[string]any {
	t.Helper()
	key, err := ecdsa.GenerateKey(curve, rand.Reader)
	require.NoError(t, err)
	point, err := key.PublicKey.Bytes()
	require.NoError(t, err)
	size := len(point) / 2
	return map[string]any{"kty": "EC", "kid": kid, "use": "sig", "crv": crv, "x": b64(point[1 : 1+size]), "y": b64(point[1+size:])}
}

func p256(t *testing.T, kid string) map[string]any {
	t.Helper()
	return ecKey(t, kid, "P-256", elliptic.P256())
}

// parse는 keys를 담은 키 집합을 읽는다.
func parse(t *testing.T, keys ...map[string]any) ([]hydraapi.JsonWebKey, error) {
	t.Helper()
	body, err := json.Marshal(map[string]any{"keys": keys})
	require.NoError(t, err)
	return keyset.Parse(body)
}

// ids는 keys의 kid다.
func ids(keys []hydraapi.JsonWebKey) []string {
	var out []string
	for _, k := range keys {
		out = append(out, k.Kid)
	}
	return out
}

// members는 key를 JSON으로 적은 객체다.
func members(t *testing.T, key hydraapi.JsonWebKey) map[string]any {
	t.Helper()
	data, err := json.Marshal(key)
	require.NoError(t, err)
	var out map[string]any
	require.NoError(t, json.Unmarshal(data, &out))
	return out
}

func TestParseAcceptedKeys(t *testing.T) {
	for name, key := range map[string]map[string]any{
		"2048비트 RSA": rsaKey("a", keyset.MinRSABits), "4096비트 RSA": rsaKey("a", keyset.MaxRSABits),
		"공개 지수가 3인 RSA": with(rsaKey("a", 2048), "e", "Aw"), "공개 지수가 2^31-1인 RSA": with(rsaKey("a", 2048), "e", "f____w"),
		"P-256 EC": with(p256(t, "a"), "alg", "ES256"),
		"P-384 EC": with(ecKey(t, "a", "P-384", elliptic.P384()), "alg", "ES384"),
		"P-521 EC": with(ecKey(t, "a", "P-521", elliptic.P521()), "alg", "ES512"),
	} {
		t.Run(name+" 공개 키는 게시한 값 그대로 읽는다", func(t *testing.T) {
			keys, err := parse(t, key)
			require.NoError(t, err)
			require.Len(t, keys, 1)
			assert.Equal(t, key, members(t, keys[0]))
		})
	}
	t.Run("kid와 alg가 없는 키도 읽는다", func(t *testing.T) {
		keys, err := parse(t, with(rsaKey("a", 2048), "kid", nil, "alg", nil))
		require.NoError(t, err)
		assert.Equal(t, []string{""}, ids(keys))
	})
	t.Run("모듈러스 앞에 0 바이트가 붙은 RSA 키는 0 바이트를 빼고 읽는다", func(t *testing.T) {
		key := rsaKey("a", 2048)
		n, err := base64.RawURLEncoding.DecodeString(key["n"].(string))
		require.NoError(t, err)
		keys, err := parse(t, with(key, "n", b64(append([]byte{0}, n...)), "e", "AAEAAQ"))
		require.NoError(t, err)
		assert.Equal(t, key, members(t, keys[0]))
	})
}

func TestParseDropsOtherMembers(t *testing.T) {
	t.Run("모르는 멤버와 인증서 멤버는 버리고 공개 값만 남긴다", func(t *testing.T) {
		key := rsaKey("a", 2048)
		keys, err := parse(t, with(key, "x5c", []string{"AAAA"}, "x5u", "https://a.example.com/c", "key_ops", []string{"verify"},
			"D", "x", "crv", "P-256", "x", "AA", "extra", map[string]any{"d": strings.Repeat("x", 10000)}))
		require.NoError(t, err)
		assert.Equal(t, key, members(t, keys[0]))
	})
	t.Run("깊이 중첩된 멤버가 있는 키는 그 멤버를 빼고 읽는다", func(t *testing.T) {
		key := p256(t, "a")
		data, err := json.Marshal(key)
		require.NoError(t, err)
		nested := strings.Repeat("[", 5000) + strings.Repeat("]", 5000)
		keys, err := keyset.Parse([]byte(`{"extra":` + nested + `,"keys":[{"extra":` + nested + `,` + string(data[1:]) + `]}`))
		require.NoError(t, err)
		assert.Equal(t, with(key, "alg", ""), members(t, keys[0]))
	})
}

func TestParseSkipsUnusableKeys(t *testing.T) {
	good := p256(t, "good")
	ec, other := p256(t, "skip"), p256(t, "other")
	short := b64(make([]byte, 31))
	for name, key := range map[string]map[string]any{
		"kty가 OKP인": {"kty": "OKP", "crv": "Ed25519", "use": "sig", "x": b64(make([]byte, 32))},
		"kty를 모르는":  {"kty": "AKP", "use": "sig", "pub": "AA"}, "kty가 없는": with(ec, "kty", nil),
		"kty를 소문자로 적은": with(ec, "kty", "ec"), "곡선이 secp256k1인": with(ec, "crv", "secp256k1"),
		"use가 없는": with(ec, "use", nil), "use가 enc인": with(ec, "use", "enc"),
		"2047비트 RSA": rsaKey("skip", keyset.MinRSABits-1), "4097비트 RSA": rsaKey("skip", keyset.MaxRSABits+1),
		"모듈러스가 짝수인": with(rsaKey("skip", 2048), "n", b64(new(big.Int).Lsh(big.NewInt(1), 2047).Bytes())),
		"모듈러스가 없는":  with(rsaKey("skip", 2048), "n", nil), "공개 지수가 없는": with(rsaKey("skip", 2048), "e", nil),
		"공개 지수가 1인": with(rsaKey("skip", 2048), "e", "AQ"), "공개 지수가 짝수인": with(rsaKey("skip", 2048), "e", "AQAA"),
		"공개 지수가 2^31보다 큰": with(rsaKey("skip", 2048), "e", "gAAAAQ"),
		"공개 지수가 아주 긴":     with(rsaKey("skip", 2048), "e", strings.Repeat("_", 1000)),
		"x가 한 바이트 짧은":     with(ec, "x", short), "y가 한 바이트 긴": with(ec, "y", b64(make([]byte, 33))),
		"x가 없는": with(ec, "x", nil), "점이 곡선 위에 없는": with(ec, "x", other["x"]), "base64url이 아닌": with(ec, "x", "+/=="),
		"좌표가 다른 곡선의 것인": with(ecKey(t, "skip", "P-384", elliptic.P384()), "crv", "P-256"),
	} {
		t.Run(name+" 키는 건너뛰고 함께 게시한 다른 키를 읽는다", func(t *testing.T) {
			keys, err := parse(t, key, good)
			require.NoError(t, err)
			assert.Equal(t, []string{"good"}, ids(keys))
		})
		t.Run(name+" 키만 있는 키 집합은 받지 않는다", func(t *testing.T) {
			_, err := parse(t, key)
			assert.Error(t, err)
		})
	}
}

func TestParseSecretMembers(t *testing.T) {
	good := p256(t, "good")
	for _, name := range []string{"d", "p", "q", "dp", "dq", "qi", "oth", "k"} {
		for kind, key := range map[string]map[string]any{
			"RSA": rsaKey("a", 2048), "EC": p256(t, "a"), "OKP": {"kty": "OKP"}, "use가 enc인": with(good, "use", "enc"),
		} {
			t.Run(name+" 멤버가 있는 "+kind+" 키가 하나라도 있으면 키 집합을 받지 않는다", func(t *testing.T) {
				_, err := parse(t, good, with(key, name, "AA"))
				assert.Error(t, err)
			})
		}
	}
	t.Run("값이 null인 d 멤버가 있어도 키 집합을 받지 않는다", func(t *testing.T) {
		data, err := json.Marshal(good)
		require.NoError(t, err)
		_, err = keyset.Parse([]byte(`{"keys":[{"d":null,` + string(data[1:]) + `]}`))
		assert.Error(t, err)
	})
	t.Run("kty가 oct인 키가 하나라도 있으면 키 집합을 받지 않는다", func(t *testing.T) {
		_, err := parse(t, good, map[string]any{"kty": "oct"})
		assert.Error(t, err)
	})
}

func TestParseSet(t *testing.T) {
	good := p256(t, "good")
	t.Run("키가 10개이면 모두 게시한 순서로 읽는다", func(t *testing.T) {
		var set []map[string]any
		var want []string
		for i := range keyset.MaxKeys {
			want = append(want, string(rune('j'-i)))
			set = append(set, with(good, "kid", want[i]))
		}
		keys, err := parse(t, set...)
		require.NoError(t, err)
		assert.Equal(t, want, ids(keys))
	})
	t.Run("키가 11개이면 건너뛸 키가 섞여 있어도 받지 않는다", func(t *testing.T) {
		_, err := parse(t, append(slices.Repeat([]map[string]any{{"kty": "OKP"}}, keyset.MaxKeys), good)...)
		assert.Error(t, err)
	})
	data, err := json.Marshal(good)
	require.NoError(t, err)
	key := string(data)
	for name, body := range map[string]string{
		"keys가 없는": `{}`, "keys가 빈 배열인": `{"keys":[]}`, "keys가 null인": `{"keys":null}`, "keys가 객체인": `{"keys":{}}`,
		"이름을 Keys로 적은": `{"Keys":[` + key + `]}`, "키가 null인": `{"keys":[null]}`, "키가 문자열인": `{"keys":["a"]}`,
		"배열인": `[` + key + `]`, "kid가 수인": `{"keys":[{"kid":1,` + key[1:] + `]}`, "kty 이름이 겹친": `{"keys":[{"kty":"EC",` + key[1:] + `]}`,
		"모르는 멤버 안의 이름이 겹친": `{"keys":[` + key + `],"extra":{"a":1,"a":2}}`, "keys가 둘인": `{"keys":[` + key + `],"keys":[]}`,
	} {
		t.Run(name+" 키 집합은 받지 않는다", func(t *testing.T) {
			_, err := keyset.Parse([]byte(body))
			assert.Error(t, err)
		})
	}
}
