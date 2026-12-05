package clientid

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFetchInvalidURLWithoutNetwork(t *testing.T) {
	invalid := []string{
		"http://client.example.com/oauth/client.json", "https://127.0.0.1/oauth/client.json",
		"https://[::1]/oauth/client.json", "https://2130706433/oauth/client.json", "https://client.example.com:443/c",
		"https://client.example.com/", "https://client.example.com/c?x", "https://app.localhost/c", "client-1",
	}
	for _, clientID := range invalid {
		t.Run(clientID+"는 이름 풀이와 연결 없이 주소 모양 오류다", func(t *testing.T) {
			f := New(Options{AllowLoopback: true, Resolver: &net.Resolver{PreferGo: true,
				Dial: func(context.Context, string, string) (net.Conn, error) {
					t.Error("이름 풀이를 시도함")
					return nil, errors.New("이름 풀이 없음")
				}}})
			f.dialer.Control = func(string, string, syscall.RawConn) error {
				t.Error("연결을 시도함")
				return errors.New("연결 없음")
			}
			_, err := f.Fetch(t.Context(), clientID)
			var failure *Error
			require.ErrorAs(t, err, &failure)
			assert.Equal(t, ReasonInvalidURL, failure.Reason)
			assert.False(t, failure.Transient)
			assert.Error(t, failure.Unwrap())
		})
	}
}

func TestTransport(t *testing.T) {
	t.Run("가져오기마다 쓰는 Transport는 프록시와 압축 없이 TLS 1.2 이상으로 정한 시간과 헤더 크기까지 기다린다", func(t *testing.T) {
		f := New(Options{})
		transport := f.transport()
		assert.Nil(t, transport.Proxy)
		assert.True(t, transport.DisableCompression)
		assert.Equal(t, uint16(tls.VersionTLS12), transport.TLSClientConfig.MinVersion)
		assert.False(t, transport.TLSClientConfig.InsecureSkipVerify)
		assert.Nil(t, transport.TLSClientConfig.RootCAs)
		assert.Equal(t, TLSHandshakeTimeout, transport.TLSHandshakeTimeout)
		assert.Equal(t, ResponseHeaderTimeout, transport.ResponseHeaderTimeout)
		assert.Equal(t, int64(MaxResponseHeaderBytes), transport.MaxResponseHeaderBytes)
		assert.Equal(t, ConnectTimeout, f.dialer.Timeout)
		assert.NotSame(t, transport, f.transport())
	})
}
