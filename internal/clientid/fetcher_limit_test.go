package clientid_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"math/big"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/clientid"
)

// limitDomains는 상한 테스트가 쓰는 등록 가능 도메인 수다. 모두 합친 상한을 도메인의 상한에 닿지 않고 채운다.
const limitDomains = (clientid.MaxFetchesPerMinute + clientid.MaxFetchesPerDomainPerMinute - 1) / clientid.MaxFetchesPerDomainPerMinute

// limitHost는 i번째 문서 호스트다. 도메인 하나에 MaxFetchesPerDomainPerMinute개씩 둔다.
func limitHost(i int) string {
	return fmt.Sprintf("c%d.example%d.com", i, i/clientid.MaxFetchesPerDomainPerMinute)
}

// serveDomains는 handler로 답하고(serve) *.example<n>.com(n < domains)의 인증서를 쓰는 TLS 서버와, hosts를 127.0.0.1로
// 푸는 설정이다.
func serveDomains(t *testing.T, handler http.HandlerFunc, domains int, hosts []string) (*docServer, clientid.Options) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1), NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	for n := range domains {
		template.DNSNames = append(template.DNSNames, fmt.Sprintf("*.example%d.com", n))
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	require.NoError(t, err)
	s := serveWith(t, handler, &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}})
	names := map[string][]string{}
	for _, host := range hosts {
		names[host] = []string{"127.0.0.1"}
	}
	return s, options(t, s, names)
}

func TestFetchPerMinuteLimit(t *testing.T) {
	t.Run("1분 동안 상한만큼 여러 도메인의 주소를 가져온 뒤의 주소는 요청하지 않고 다시 시도할 수 있는 연결 오류다", func(t *testing.T) {
		var hosts []string
		for i := range clientid.MaxFetchesPerMinute + 1 {
			hosts = append(hosts, limitHost(i))
		}
		s, opts := serveDomains(t, nil, limitDomains+1, hosts)
		f := clientid.New(opts)
		for i := range clientid.MaxFetchesPerMinute {
			_, err := f.Fetch(t.Context(), "https://"+hosts[i]+"/c")
			require.NoError(t, err, "%d번째", i+1)
		}
		_, err := f.Fetch(t.Context(), "https://"+hosts[clientid.MaxFetchesPerMinute]+"/c")
		requireFailure(t, err, clientid.ReasonUnreachable, true)
		requests, _ := s.seen()
		assert.Len(t, requests, clientid.MaxFetchesPerMinute)
	})
}

func TestFetchPerDomainLimit(t *testing.T) {
	t.Run("한 도메인의 하위 도메인 주소를 상한만큼 가져온 뒤의 하위 도메인은 요청하지 않고 다시 시도할 수 있는 연결 오류이고 다른 도메인은 가져온다", func(t *testing.T) {
		var hosts []string
		for i := range clientid.MaxFetchesPerDomainPerMinute + 1 {
			hosts = append(hosts, fmt.Sprintf("c%d.example0.com", i))
		}
		hosts = append(hosts, "c.example1.com")
		s, opts := serveDomains(t, nil, 2, hosts)
		f := clientid.New(opts)
		for i := range clientid.MaxFetchesPerDomainPerMinute {
			_, err := f.Fetch(t.Context(), "https://"+hosts[i]+"/c")
			require.NoError(t, err, "%d번째", i+1)
		}
		_, err := f.Fetch(t.Context(), "https://"+hosts[clientid.MaxFetchesPerDomainPerMinute]+"/c")
		requireFailure(t, err, clientid.ReasonUnreachable, true)
		requests, _ := s.seen()
		assert.Len(t, requests, clientid.MaxFetchesPerDomainPerMinute)
		_, err = f.Fetch(t.Context(), "https://c.example1.com/c")
		require.NoError(t, err)
	})
}

func TestFetchTrustedLimit(t *testing.T) {
	t.Run("모두 합친 상한에 닿은 뒤에도 믿는 클라이언트의 문서는 가져오고 다른 문서는 요청하지 않는다", func(t *testing.T) {
		var hosts []string
		for i := range clientid.MaxFetchesPerMinute {
			hosts = append(hosts, limitHost(i))
		}
		trusted, other := "trusted.example9.com", "other.example9.com"
		hosts = append(hosts, trusted, other)
		s, opts := serveDomains(t, nil, limitDomains+10, hosts)
		f := clientid.New(opts)
		f.Trusted = func(id string) bool { return id == "https://"+trusted+"/c" }
		for i := range clientid.MaxFetchesPerMinute {
			_, err := f.Fetch(t.Context(), "https://"+hosts[i]+"/c")
			require.NoError(t, err, "%d번째", i+1)
		}
		_, err := f.Fetch(t.Context(), "https://"+other+"/c")
		requireFailure(t, err, clientid.ReasonUnreachable, true)
		_, err = f.Fetch(t.Context(), "https://"+trusted+"/c")
		require.NoError(t, err)
		requests, _ := s.seen()
		assert.Len(t, requests, clientid.MaxFetchesPerMinute+1)
	})
	t.Run("믿는 클라이언트의 문서도 등록 가능 도메인의 상한은 넘지 않는다", func(t *testing.T) {
		var hosts []string
		for i := range clientid.MaxFetchesPerDomainPerMinute + 1 {
			hosts = append(hosts, fmt.Sprintf("c%d.example0.com", i))
		}
		_, opts := serveDomains(t, nil, 1, hosts)
		f := clientid.New(opts)
		f.Trusted = func(string) bool { return true }
		for i := range clientid.MaxFetchesPerDomainPerMinute {
			_, err := f.Fetch(t.Context(), "https://"+hosts[i]+"/c")
			require.NoError(t, err, "%d번째", i+1)
		}
		_, err := f.Fetch(t.Context(), "https://"+hosts[clientid.MaxFetchesPerDomainPerMinute]+"/c")
		requireFailure(t, err, clientid.ReasonUnreachable, true)
	})
}
