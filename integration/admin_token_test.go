//go:build integration

package integration

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// jwksPort는 테스트가 JWKS 서버를 띄우는 포트다(features.env의 ADMIN_JWT_JWKS_URI).
const jwksPort = 9100

// signer는 테스트용 토큰 발급자의 ES256 서명 키다.
type signer struct {
	key *ecdsa.PrivateKey
	kid string
}

func newSigner(t *testing.T, kid string) *signer {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	return &signer{key: key, kid: kid}
}

var b64 = base64.RawURLEncoding

// jwks는 공개 키 하나를 담은 JWKS 문서다.
func (s *signer) jwks() []byte {
	point, _ := s.key.PublicKey.Bytes()
	out, _ := json.Marshal(map[string]any{"keys": []any{map[string]any{
		"kty": "EC", "crv": "P-256", "alg": "ES256", "use": "sig", "kid": s.kid,
		"x": b64.EncodeToString(point[1:33]), "y": b64.EncodeToString(point[33:65]),
	}}})
	return out
}

// token은 claims를 담아 서명한 JWT다.
func (s *signer) token(t *testing.T, claims map[string]any) string {
	t.Helper()
	header, _ := json.Marshal(map[string]any{"alg": "ES256", "typ": "JWT", "kid": s.kid})
	payload, _ := json.Marshal(claims)
	input := b64.EncodeToString(header) + "." + b64.EncodeToString(payload)
	digest := sha256.Sum256([]byte(input))
	r, sv, err := ecdsa.Sign(rand.Reader, s.key, digest[:])
	require.NoError(t, err)
	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	sv.FillBytes(sig[32:])
	return input + "." + b64.EncodeToString(sig)
}

// claims는 features.env의 값에 맞는 토큰 내용에 change를 덮은 것이다.
func claims(change map[string]any) map[string]any {
	now := time.Now()
	c := map[string]any{
		"iss": "https://issuer.test", "aud": "auth-admin", "sub": "app-server",
		"iat": now.Unix(), "exp": now.Add(5 * time.Minute).Unix(),
	}
	for k, v := range change {
		c[k] = v
	}
	return c
}

var (
	issuerOnce sync.Once
	issuerKey  *signer
)

// startIssuer는 127.0.0.1:jwksPort에 발급자의 JWKS를 응답하는 서버를 띄우고 발급자를 반환한다. 서버는 테스트 프로세스가
// 끝날 때까지 둔다(Envoy가 시작할 때와 주기적으로 키를 받는다).
func startIssuer(t *testing.T) *signer {
	t.Helper()
	issuerOnce.Do(func() {
		issuerKey = newSigner(t, "admin-key-1")
		lis := listen(t, jwksPort)
		mux := http.NewServeMux()
		mux.HandleFunc("/jwks.json", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(issuerKey.jwks())
		})
		go func() { _ = (&http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second}).Serve(lis) }()
	})
	return issuerKey
}
