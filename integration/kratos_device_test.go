//go:build integration

package integration

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

// clientAddressHeaders는 Kratos가 세션의 기기 주소와 위치를 정할 때 읽는 헤더에 클라이언트가 직접 넣은 값이다.
var clientAddressHeaders = http.Header{
	"True-Client-Ip":   {"198.51.100.10"},
	"Cf-Connecting-Ip": {"198.51.100.11"},
	"X-Real-Ip":        {"198.51.100.12"},
	"X-Forwarded-For":  {"198.51.100.13"},
	"Cf-Ipcity":        {"c"},
	"Cf-Ipcountry":     {"k"},
	"X-Client-Ip":      nil,
}

// deviceAddress는 header로 email의 API 플로우 비밀번호 로그인을 제출해 받은 세션의 기기 주소와 위치를 돌려준다.
func deviceAddress(t *testing.T, email string, header http.Header) (address, location string) {
	t.Helper()
	resp := submit(t, "/identity/self-service/login?flow="+newFlow(t, "login"), header,
		`{"method":"password","identifier":"`+email+`","password":"`+password+`"}`)
	require.Equal(t, 200, resp.status, "로그인 응답: %s", resp.body)
	var login struct {
		Session struct {
			Devices []struct {
				IPAddress string `json:"ip_address"`
				Location  string `json:"location"`
			} `json:"devices"`
		} `json:"session"`
	}
	require.NoError(t, json.Unmarshal([]byte(resp.body), &login), "로그인 응답: %s", resp.body)
	require.Len(t, login.Session.Devices, 1, "로그인 응답: %s", resp.body)
	return login.Session.Devices[0].IPAddress, login.Session.Devices[0].Location
}

func TestEnvoyWithKratosDeviceAddress(t *testing.T) {
	startKratosPolicy(t)

	// 식별자별 요청 제한은 클라이언트 주소와 상관없이 같은 식별자의 로그인을 함께 세므로, 하위 테스트마다 회원을 따로 만든다
	t.Run("클라이언트 주소 헤더의 IP가 세션의 기기 주소가 된다", func(t *testing.T) {
		email := newMember(t, password)
		address, location := deviceAddress(t, email, http.Header{"X-Client-Ip": {"203.0.113.30"}})
		require.Equal(t, "203.0.113.30", address)
		require.Empty(t, location)
	})
	t.Run("클라이언트가 보낸 주소·위치 헤더는 세션의 기기 주소와 위치가 되지 않는다", func(t *testing.T) {
		email := newMember(t, password)
		header := clientAddressHeaders.Clone()
		header.Set("X-Client-Ip", "203.0.113.31")
		address, location := deviceAddress(t, email, header)
		require.Equal(t, "203.0.113.31", address)
		require.Empty(t, location)
	})
	t.Run("클라이언트 주소 헤더가 없으면 클라이언트가 보낸 주소 헤더와 상관없이 Envoy에 연결한 쪽 주소가 기기 주소가 된다", func(t *testing.T) {
		email := newMember(t, password)
		address, location := deviceAddress(t, email, clientAddressHeaders.Clone())
		require.Equal(t, "127.0.0.1", address)
		require.Empty(t, location)
	})
	t.Run("클라이언트 주소 헤더 값이 IP 하나가 아니면 Envoy에 연결한 쪽 주소가 기기 주소가 된다", func(t *testing.T) {
		email := newMember(t, password)
		for _, value := range []string{"203.0.113.32, 203.0.113.33", "unknown", "203.0.113.34:443"} {
			address, _ := deviceAddress(t, email, http.Header{"X-Client-Ip": {value}})
			require.Equal(t, "127.0.0.1", address, value)
		}
	})
}
