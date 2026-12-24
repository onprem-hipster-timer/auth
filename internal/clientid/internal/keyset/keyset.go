// Package keyset은 private_key_jwt 클라이언트가 jwks_uri에 게시한 키 집합(RFC 7517)에서 Hydra 클라이언트에 등록할 공개 키를 읽는다.
package keyset

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"encoding/base64"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"math/big"
	"slices"

	"github.com/onprem-hipster-timer/auth/internal/ory/hydraapi"
)

// 키 집합의 상한과 RSA 키의 모듈러스 길이.
const (
	// MaxKeys는 키 집합에 있는 항목 수의 상한이다. 등록하지 않는 항목도 센다.
	MaxKeys    = 10
	MinRSABits = 2048
	MaxRSABits = 4096
)

// maxExponentBits는 RSA 공개 지수의 길이 상한이다. Go의 crypto/rsa가 서명을 확인하는 상한(2^31-1)과 같다.
const maxExponentBits = 31

// curves는 EC 키의 받는 곡선이다. Hydra가 서명을 확인하는 ES256, ES384, ES512의 곡선이다.
var curves = map[string]elliptic.Curve{"P-256": elliptic.P256(), "P-384": elliptic.P384(), "P-521": elliptic.P521()}

// Parse는 키 집합 body의 항목 중 Hydra가 client_assertion의 서명을 확인할 수 있는 공개 키를 body의 순서대로 읽는다. 키는 읽은
// 값으로 새로 만들고, 종류(kty)마다 정한 공개 값과 kid, use, alg 밖의 멤버는 버린다.
//
// 등록하는 키는 use가 sig이고(Hydra는 다른 키를 쓰지 않는다), 모듈러스가 MinRSABits~MaxRSABits비트의 홀수인 RSA 키나 curves의 EC 키다. 그 밖의
// 항목은 건너뛰어 다른 종류의 키를 함께 게시한 클라이언트도 받는다(RFC 7517 5절).
//
// 항목이 없거나 MaxKeys개를 넘거나, 비밀 값을 담은 항목이 하나라도 있거나, 등록할 키가 없으면 오류다.
func Parse(body []byte) ([]hydraapi.JsonWebKey, error) {
	var set struct {
		Keys []jwk `json:"keys"`
	}
	if err := json.Unmarshal(body, &set); err != nil {
		return nil, fmt.Errorf("키 집합으로 읽을 수 없음: %w", err)
	}
	if n := len(set.Keys); n == 0 || n > MaxKeys {
		return nil, fmt.Errorf("키가 %d개임", n)
	}
	if i := slices.IndexFunc(set.Keys, jwk.secret); i >= 0 {
		return nil, fmt.Errorf("%d번째 키가 공개 키가 아님", i+1)
	}
	var keys []hydraapi.JsonWebKey
	var skipped error
	for i, k := range set.Keys {
		key, err := k.public()
		if err != nil {
			skipped = errors.Join(skipped, fmt.Errorf("%d번째 키: %w", i+1, err))
			continue
		}
		keys = append(keys, key)
	}
	if len(keys) == 0 {
		return nil, errors.Join(errors.New("등록할 키가 없음"), skipped)
	}
	return keys, nil
}

// secret은 k가 대칭 키이거나 비밀 값을 담는 멤버가 있는지다. 멤버의 값은 보지 않는다.
func (k jwk) secret() bool {
	members := []jsontext.Value{k.D, k.P, k.Q, k.DP, k.DQ, k.QI, k.Oth, k.K}
	return k.Type == "oct" || slices.ContainsFunc(members, func(v jsontext.Value) bool { return v != nil })
}

// public은 k의 공개 값으로 새로 만든 키다. 등록하지 않는 키이면 오류다.
func (k jwk) public() (hydraapi.JsonWebKey, error) {
	key := hydraapi.JsonWebKey{Kty: k.Type, Kid: k.ID, Use: k.Use, Alg: k.Algorithm}
	if k.Use != "sig" {
		return key, fmt.Errorf("use가 %q임", k.Use)
	}
	var err error
	switch k.Type {
	case "RSA":
		key.N, key.E, err = k.rsa()
	case "EC":
		key.Crv = &k.Curve
		key.X, key.Y, err = k.ec()
	default:
		err = fmt.Errorf("kty가 %q임", k.Type)
	}
	return key, err
}

// rsa는 RSA 키의 모듈러스와 공개 지수다. 앞의 0 바이트를 빼고 다시 적는다. 모듈러스는 홀수여야 하고, 지수는
// maxExponentBits비트까지의 3 이상인 홀수여야 한다.
func (k jwk) rsa() (n, e *string, err error) {
	modulus, nErr := decode(k.N)
	exponent, eErr := decode(k.E)
	if err := errors.Join(nErr, eErr); err != nil {
		return nil, nil, err
	}
	modulusInt, exponentInt := new(big.Int).SetBytes(modulus), new(big.Int).SetBytes(exponent)
	if bits := modulusInt.BitLen(); bits < MinRSABits || bits > MaxRSABits {
		return nil, nil, fmt.Errorf("RSA 모듈러스가 %d비트임", bits)
	}
	if modulusInt.Bit(0) == 0 {
		return nil, nil, errors.New("RSA 모듈러스가 짝수임")
	}
	if value := exponentInt.Int64(); exponentInt.BitLen() > maxExponentBits || value < 3 || value%2 == 0 {
		return nil, nil, errors.New("받지 않는 RSA 공개 지수")
	}
	return encode(modulusInt.Bytes()), encode(exponentInt.Bytes()), nil
}

// ec는 EC 키의 좌표다. 좌표는 곡선이 정한 길이여야 하고(RFC 7518 6.2.1.2), 점이 곡선 위에 있어야 한다.
func (k jwk) ec() (x, y *string, err error) {
	curve, ok := curves[k.Curve]
	if !ok {
		return nil, nil, fmt.Errorf("crv가 %q임", k.Curve)
	}
	pointX, xErr := decode(k.X)
	pointY, yErr := decode(k.Y)
	if err := errors.Join(xErr, yErr); err != nil {
		return nil, nil, err
	}
	if size := (curve.Params().BitSize + 7) / 8; len(pointX) != size || len(pointY) != size {
		return nil, nil, errors.New("EC 좌표의 길이가 곡선과 맞지 않음")
	}
	if _, err := ecdsa.ParseUncompressedPublicKey(curve, slices.Concat([]byte{4}, pointX, pointY)); err != nil {
		return nil, nil, err
	}
	return encode(pointX), encode(pointY), nil
}

func decode(s string) ([]byte, error) { return base64.RawURLEncoding.Strict().DecodeString(s) }

func encode(b []byte) *string {
	s := base64.RawURLEncoding.EncodeToString(b)
	return &s
}
