//go:build integration

package integration

import (
	"context"
	"crypto/tls"
	"encoding/binary"
	"io"
	"net"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

var kratosAdminReady = "http://127.0.0.1:" + strconv.Itoa(layout.KratosAdminPort) + "/admin/health/ready"

// postgresExec는 postgres-mlkem의 postgres 데이터베이스에 postgres 사용자(trust 인증)로 TLS 연결해 sql을 단순 질의로
// 실행한다. 서버가 오류로 답하면 테스트를 멈춘다. Cleanup에서도 부를 수 있게 t의 컨텍스트가 취소돼도 연결한다.
func postgresExec(t *testing.T, sql string) {
	t.Helper()
	var d net.Dialer
	raw, err := d.DialContext(context.WithoutCancel(t.Context()), "tcp", postgresMLKEM.address)
	require.NoError(t, err)
	defer func() { _ = raw.Close() }()
	require.NoError(t, raw.SetDeadline(time.Now().Add(10*time.Second)))
	_, err = raw.Write(sslRequest)
	require.NoError(t, err)
	answer := make([]byte, 1)
	_, err = io.ReadFull(raw, answer)
	require.NoError(t, err)
	require.Equal(t, "S", string(answer), "PostgreSQL이 TLS 연결을 받지 않음")
	host, _, _ := net.SplitHostPort(postgresMLKEM.address)
	conn := tls.Client(raw, &tls.Config{ServerName: host, MinVersion: tls.VersionTLS13})

	// StartupMessage: 프로토콜 3.0 뒤에 이름과 값을 0으로 끝내 잇고, 마지막에 0을 하나 더 붙인다
	startup := binary.BigEndian.AppendUint32(nil, 3<<16)
	for _, s := range []string{"user", "postgres", "database", "postgres", ""} {
		startup = append(append(startup, s...), 0)
	}
	_, err = conn.Write(append(binary.BigEndian.AppendUint32(nil, uint32(len(startup)+4)), startup...))
	require.NoError(t, err)
	readUntilReady(t, conn)
	query := append([]byte(sql), 0)
	_, err = conn.Write(append(binary.BigEndian.AppendUint32([]byte{'Q'}, uint32(len(query)+4)), query...))
	require.NoError(t, err)
	readUntilReady(t, conn)
}

// readUntilReady는 PostgreSQL 서버 메시지를 ReadyForQuery('Z')까지 읽는다. ErrorResponse('E')가 오면 그 내용으로 테스트를
// 멈춘다.
func readUntilReady(t *testing.T, r io.Reader) {
	t.Helper()
	for {
		header := make([]byte, 5)
		_, err := io.ReadFull(r, header)
		require.NoError(t, err)
		body := make([]byte, binary.BigEndian.Uint32(header[1:])-4)
		_, err = io.ReadFull(r, body)
		require.NoError(t, err)
		switch header[0] {
		case 'E':
			require.Failf(t, "PostgreSQL이 오류로 답함", "%q", body)
		case 'R':
			require.Equal(t, uint32(0), binary.BigEndian.Uint32(body), "PostgreSQL이 인증을 요구함")
		case 'Z':
			return
		}
	}
}

// allowConnections는 database 데이터베이스가 새 연결을 받을지 정한다. 받지 않게 하면 이미 열린 연결도 끊는다.
func allowConnections(t *testing.T, database string, allow bool) {
	t.Helper()
	sql := "ALTER DATABASE " + database + " ALLOW_CONNECTIONS " + strconv.FormatBool(allow) + ";"
	if !allow {
		sql += " SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = '" + database + "';"
	}
	postgresExec(t, sql)
}

// waitForReady는 layout.ReadyPath가 status로 답할 때까지 30초 동안 layout.ReadyLimitInterval마다 요청하고 그 응답을 반환한다.
func waitForReady(t *testing.T, status int) reply {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	var last reply
	for time.Now().Before(deadline) {
		waitReadyToken()
		if last = doQuietly(t, "GET", layout.ReadyPath, "", ""); last.err == nil && last.status == status {
			return last
		}
	}
	require.Failf(t, "응답이 바뀌지 않음", "30초 안에 %s가 %d로 답하지 않음. 마지막 응답 %+v", layout.ReadyPath, status, last)
	return last
}

func TestPostQuantumReady(t *testing.T) {
	requireConnects(t, "Kratos → PostgreSQL", readyWithin, ready(t, kratosAdminReady))
	requireConnects(t, "Hydra → PostgreSQL", readyWithin, ready(t, hydraReady))
	startConsent(t)
	startHydraPolicy(t)
	startHookClient(t)
	waitForHealth(t, 200, 30*time.Second)
	waitForReady(t, 200)
	parent := t

	for _, c := range []struct{ name, database string }{{"Kratos", "kratos"}, {"Hydra", "hydra"}} {
		t.Run("PostgreSQL이 "+c.name+"의 연결을 받지 않으면 /health/ready는 503이고 /health/alive는 200이다", func(t *testing.T) {
			parent.Cleanup(func() { allowConnections(parent, c.database, true) })
			allowConnections(t, c.database, false)
			resp := waitForReady(t, 503)
			// Kratos가 준비되지 않았으면 Envoy가 답하고, Hydra의 503은 본문까지 그대로 온다
			require.Equal(t, c.name == "Kratos", resp.body == unavailable, "응답 %+v", resp)
			require.NotEmpty(t, resp.body)
			// Envoy가 비정상으로 볼 만큼 검사한 뒤에도 /health/alive는 그대로다
			time.Sleep(healthDownWithin)
			require.Equal(t, 200, do(t, "GET", layout.AlivePath, "", "").status)
		})
		t.Run("PostgreSQL이 "+c.name+"의 연결을 다시 받으면 재시작하지 않아도 /health/ready가 200이다", func(t *testing.T) {
			allowConnections(t, c.database, true)
			waitForReady(t, 200)
		})
	}
	t.Run("RATE_LIMIT_ENABLED가 false이면 같은 주소의 로그인 제출은 429로 답하지 않지만 /health/ready는 5번을 넘는 요청에 429로 답한다", func(t *testing.T) {
		for range addressLimit + 10 {
			resp := do(t, "POST", "/identity/self-service/login/api", "", "")
			require.NotEqual(t, 429, resp.status, "로그인 제출 응답 %+v", resp)
		}
		requireReadyLimited(t)
	})
}
