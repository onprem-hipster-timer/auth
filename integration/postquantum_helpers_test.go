//go:build integration

package integration

import (
	"crypto/tls"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// mlkemPeer는 compose.postquantum.override.yaml이 띄우는, TLS 1.3과 X25519MLKEM768만 받는 서버다.
type mlkemPeer struct {
	name, address string
	// postgres이면 TLS를 시작하기 전에 PostgreSQL의 SSLRequest를 보낸다.
	postgres bool
}

var (
	postgresMLKEM = mlkemPeer{name: "PostgreSQL", address: "postgres-mlkem:5432", postgres: true}
	httpsMLKEM    = mlkemPeer{name: "https 서버", address: "https-mlkem:8443"}
)

// sslRequest는 PostgreSQL 클라이언트가 TLS를 시작하자고 보내는 메시지다(길이 8, 코드 80877103).
var sslRequest = binary.BigEndian.AppendUint32(binary.BigEndian.AppendUint32(nil, 8), 80877103)

// handshake는 curves만 제안하는 TLS 1.3 클라이언트로 peer에 연결해 협상한 그룹을 돌려준다. 인증서는 SSL_CERT_FILE의 CA로 확인한다.
func handshake(t *testing.T, peer mlkemPeer, curves []tls.CurveID) (tls.CurveID, error) {
	t.Helper()
	var d net.Dialer
	conn, err := d.DialContext(t.Context(), "tcp", peer.address)
	require.NoError(t, err, "%s(%s)에 TCP로 연결하지 못함", peer.name, peer.address)
	defer func() { _ = conn.Close() }()
	require.NoError(t, conn.SetDeadline(time.Now().Add(5*time.Second)))
	if peer.postgres {
		_, err = conn.Write(sslRequest)
		require.NoError(t, err)
		answer := make([]byte, 1)
		_, err = io.ReadFull(conn, answer)
		require.NoError(t, err)
		require.Equal(t, "S", string(answer), "PostgreSQL이 TLS 연결을 받지 않음")
	}
	host, _, _ := net.SplitHostPort(peer.address)
	tc := tls.Client(conn, &tls.Config{ServerName: host, MinVersion: tls.VersionTLS13, CurvePreferences: curves})
	err = tc.HandshakeContext(t.Context())
	return tc.ConnectionState().CurveID, err
}

// requireRejected는 curves만 제안한 연결을 peer가 TLS 경고로 거절하는지 확인한다.
func requireRejected(t *testing.T, peer mlkemPeer, curves []tls.CurveID) {
	t.Helper()
	group, err := handshake(t, peer, curves)
	// 서버가 보낸 TLS 경고는 "remote error: tls: <경고>"로 온다
	require.ErrorContains(t, err, "remote error: tls:",
		"%s(%s): %v만 제안한 연결이 거절되지 않음(협상한 그룹 %v). 이 서버로는 X25519MLKEM768 연결을 확인할 수 없음",
		peer.name, peer.address, curves, group)
}

// errNotYet은 requireConnects가 아직 한 번도 시도하지 않았을 때의 결과다.
var errNotYet = errors.New("아직 응답이 없음")

// requireConnects는 try가 nil을 돌려줄 때까지 within 동안 다시 시도한다. 끝내 실패하면 hop 구간에서 X25519MLKEM768로
// 연결하지 못했다고 마지막 오류와 함께 알린다.
func requireConnects(t *testing.T, hop string, within time.Duration, try func() error) {
	t.Helper()
	deadline := time.Now().Add(within)
	err := errNotYet
	for time.Now().Before(deadline) {
		if err = try(); err == nil {
			return
		}
		time.Sleep(time.Second)
	}
	require.Failf(t, hop+" 구간이 X25519MLKEM768로 연결되지 않음",
		"%s 동안 연결을 기다림. 마지막 결과: %v", within, err)
}
