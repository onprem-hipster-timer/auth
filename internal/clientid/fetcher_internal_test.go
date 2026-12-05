package clientid

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/clientid/internal/cache"
	"github.com/onprem-hipster-timer/auth/internal/config/envvar"
)

// offline은 이름 풀이나 연결을 시도하면 테스트를 실패시키는 Fetcher다.
func offline(t *testing.T) *Fetcher {
	t.Helper()
	f := New(Options{AllowLoopback: true, Resolver: &net.Resolver{PreferGo: true,
		Dial: func(context.Context, string, string) (net.Conn, error) {
			t.Error("이름 풀이를 시도함")
			return nil, errors.New("이름 풀이 없음")
		}}})
	f.dialer.Net.Control = func(string, string, syscall.RawConn) error {
		t.Error("연결을 시도함")
		return errors.New("연결 없음")
	}
	return f
}

func TestFetchInvalidURLWithoutNetwork(t *testing.T) {
	invalid := []string{
		"http://client.example.com/oauth/client.json", "https://127.0.0.1/oauth/client.json",
		"https://[::1]/oauth/client.json", "https://2130706433/oauth/client.json", "https://client.example.com:443/c",
		"https://client.example.com/", "https://client.example.com/c?x", "https://app.localhost/c", "client-1",
	}
	for _, clientID := range invalid {
		t.Run(clientID+"는 이름 풀이와 연결 없이 주소 모양 오류다", func(t *testing.T) {
			_, err := offline(t).Fetch(t.Context(), clientID)
			var failure *Error
			require.ErrorAs(t, err, &failure)
			assert.Equal(t, ReasonInvalidURL, failure.Reason)
			assert.False(t, failure.Transient)
			assert.Error(t, failure.Unwrap())
		})
	}
}

func TestTransport(t *testing.T) {
	t.Run("가져오기마다 쓰는 Transport는 프록시 환경 변수와 압축 없이 정한 시간과 헤더 크기까지 기다린다", func(t *testing.T) {
		f := New(Options{})
		transport := f.transport()
		assert.Nil(t, transport.Proxy)
		assert.True(t, transport.DisableCompression)
		assert.Equal(t, ResponseHeaderTimeout, transport.ResponseHeaderTimeout)
		assert.Equal(t, int64(MaxResponseHeaderBytes), transport.MaxResponseHeaderBytes)
		assert.NotSame(t, transport, f.transport())
	})
	t.Run("TLS 연결은 1.2 이상이고 서버 인증서를 문서 호스트 이름으로 확인한다", func(t *testing.T) {
		f := New(Options{})
		config := f.dialer.TLSConfig("client.example.com")
		assert.Equal(t, uint16(tls.VersionTLS12), config.MinVersion)
		assert.False(t, config.InsecureSkipVerify)
		assert.Nil(t, config.RootCAs)
		assert.Equal(t, "client.example.com", config.ServerName)
		assert.Equal(t, TLSHandshakeTimeout, f.dialer.HandshakeTimeout)
	})
	t.Run("운영의 빈 설정은 CLIENT_ID_METADATA_PROXY 기본값의 프록시로 443 포트에 3초까지 연결한다", func(t *testing.T) {
		f := New(Options{})
		assert.Equal(t, envvar.ClientIDMetadataProxy.Default, f.dialer.Proxy)
		assert.Equal(t, uint16(443), f.dialer.Port)
		assert.False(t, f.dialer.AllowLoopback)
		assert.Equal(t, ConnectTimeout, f.dialer.Net.Timeout)
	})
	t.Run("https가 아닌 연결은 열지 않는다", func(t *testing.T) {
		_, err := New(Options{}).transport().DialContext(t.Context(), "tcp", "client.example.com:80")
		assert.ErrorIs(t, err, errNotHTTPS)
	})
}

func TestFetchWaitsForSlot(t *testing.T) {
	t.Parallel()
	t.Run("요청할 자리가 5초 안에 나지 않으면 이름 풀이와 연결 없이 다시 시도할 수 있는 연결 오류다", func(t *testing.T) {
		f := offline(t)
		for range MaxConcurrentFetches {
			f.slots <- struct{}{}
		}
		start := time.Now()
		_, err := f.Fetch(context.Background(), "https://client.example.com/oauth/client.json")
		var failure *Error
		require.ErrorAs(t, err, &failure)
		assert.Equal(t, ReasonUnreachable, failure.Reason)
		assert.True(t, failure.Transient)
		assert.ErrorIs(t, err, context.DeadlineExceeded)
		assert.GreaterOrEqual(t, time.Since(start), FetchTimeout)
	})
}

func TestFetchLimit(t *testing.T) {
	t.Run("상한에 닿으면 이름 풀이와 연결 없이 다시 시도할 수 있는 연결 오류다", func(t *testing.T) {
		f := offline(t)
		f.budget = cache.PerMinute(0, time.Now)
		_, err := f.Fetch(t.Context(), "https://client.example.com/oauth/client.json")
		var failure *Error
		require.ErrorAs(t, err, &failure)
		assert.Equal(t, ReasonUnreachable, failure.Reason)
		assert.True(t, failure.Transient)
		assert.ErrorIs(t, err, errFetchLimit)
	})
	t.Run("주소 모양이 맞지 않는 client_id는 상한을 쓰지 않는다", func(t *testing.T) {
		f := offline(t)
		f.budget = cache.PerMinute(1, time.Now)
		_, err := f.Fetch(t.Context(), "http://client.example.com/oauth/client.json")
		require.Error(t, err)
		assert.True(t, f.budget.Take())
	})
}
