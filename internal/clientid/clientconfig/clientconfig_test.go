package clientconfig_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/clientid/clientconfig"
)

// setSettingsEnv는 세 설정 환경 변수를 trusted, read, write로 둔다.
func setSettingsEnv(t *testing.T, trusted, read, write string) {
	t.Helper()
	t.Setenv("CLIENT_ID_METADATA_TRUSTED_CLIENTS", trusted)
	t.Setenv("CLIENT_ID_METADATA_READ_SCOPE", read)
	t.Setenv("CLIENT_ID_METADATA_WRITE_SCOPE", write)
}

func TestSettingsFromEnv(t *testing.T) {
	t.Run("값이 없으면 믿는 클라이언트가 없고 scope는 mcp:read, mcp:write다", func(t *testing.T) {
		setSettingsEnv(t, "", "", "")
		s, err := clientconfig.FromEnv()
		require.NoError(t, err)
		assert.Equal(t, clientconfig.Default(), s)
		assert.Equal(t, []string{"mcp:read", "mcp:write", "offline_access", "offline", "openid"}, s.Scope())
	})
	t.Run("쉼표로 나눈 client_id는 앞뒤 공백을 빼고 글자 그대로 같은 주소만 믿는다", func(t *testing.T) {
		setSettingsEnv(t, "https://a.example.com/c.json, https://b.example.com/c.json", "files:read", "files:write")
		s, err := clientconfig.FromEnv()
		require.NoError(t, err)
		assert.Equal(t, []string{"https://a.example.com/c.json", "https://b.example.com/c.json"}, s.Trusted)
		assert.Equal(t, []string{"files:read", "files:write", "offline_access", "offline", "openid"}, s.Scope())
		assert.True(t, s.IsTrusted("https://b.example.com/c.json"))
		for _, id := range []string{"https://b.example.com/c.json/", "https://b.example.com/other.json", "https://B.example.com/c.json",
			"https://x.b.example.com/c.json", "b.example.com"} {
			assert.False(t, s.IsTrusted(id), id)
		}
	})
	for name, env := range map[string][3]string{
		"빈 항목이 있는 목록":                {"https://a.example.com/c.json,", "", ""},
		"client_id로 받지 않는 주소":        {"https://a.example.com/c.json,http://b.example.com/c.json", "", ""},
		"경로 없는 주소":                   {"https://a.example.com", "", ""},
		"공백이 있는 scope":               {"", "mcp read", ""},
		"따옴표가 있는 scope":              {"", "", `mcp"write`},
		"ASCII가 아닌 scope":            {"", "읽기", ""},
		"offline_access인 scope":      {"", "offline_access", ""},
		"openid인 scope":              {"", "", "openid"},
		"offline인 scope":             {"", "offline", ""},
		"읽기와 쓰기가 같은 scope":           {"", "mcp", "mcp"},
		"기본값의 쓰기 scope와 같은 읽기 scope": {"", "mcp:write", ""},
	} {
		t.Run(name+"이면 오류를 반환한다", func(t *testing.T) {
			setSettingsEnv(t, env[0], env[1], env[2])
			_, err := clientconfig.FromEnv()
			require.Error(t, err)
		})
	}
}

func TestSettingsFromEnvResources(t *testing.T) {
	t.Run("값이 없으면 지정할 수 있는 resource가 없다", func(t *testing.T) {
		setSettingsEnv(t, "", "", "")
		t.Setenv("CLIENT_ID_METADATA_RESOURCES", "")
		s, err := clientconfig.FromEnv()
		require.NoError(t, err)
		assert.Empty(t, s.Resources)
	})
	t.Run("쉼표로 나눈 resource는 앞뒤 공백을 빼고 글자 그대로 둔다", func(t *testing.T) {
		setSettingsEnv(t, "", "", "")
		t.Setenv("CLIENT_ID_METADATA_RESOURCES", "https://mcp.example.com/mcp, https://MCP.example.net")
		s, err := clientconfig.FromEnv()
		require.NoError(t, err)
		assert.Equal(t, []string{"https://mcp.example.com/mcp", "https://MCP.example.net"}, s.Resources)
	})
	for name, value := range map[string]string{
		"빈 항목이 있는 목록":    "https://mcp.example.com,",
		"http 주소":        "http://mcp.example.com",
		"프래그먼트가 있는 주소":   "https://mcp.example.com/mcp#a",
		"빈 프래그먼트가 있는 주소": "https://mcp.example.com/mcp#",
		"상대 주소":          "/mcp",
		"호스트가 없는 주소":     "https:///mcp",
	} {
		t.Run("resource가 "+name+"이면 오류를 반환한다", func(t *testing.T) {
			setSettingsEnv(t, "", "", "")
			t.Setenv("CLIENT_ID_METADATA_RESOURCES", value)
			_, err := clientconfig.FromEnv()
			require.Error(t, err)
		})
	}
}

func TestSettingsIsOwnIdentifier(t *testing.T) {
	s := clientconfig.Settings{
		Issuer:    "https://auth.example.com/tenant/",
		Resources: []string{"https://mcp.example.com/mcp", "https://api.example.net"},
	}
	for name, id := range map[string]string{
		"issuer와 같은 client_id":   "https://auth.example.com/tenant/",
		"resource와 같은 client_id": "https://mcp.example.com/mcp",
	} {
		t.Run(name+"는 이 서버의 주소다", func(t *testing.T) {
			assert.True(t, s.IsOwnIdentifier(id))
		})
	}
	for name, id := range map[string]string{
		"issuer와 호스트만 같고 경로가 다른 client_id":   "https://auth.example.com/tenant/client.json",
		"resource와 호스트만 같고 경로가 다른 client_id": "https://mcp.example.com/oauth/client.json",
		"resource에 끝의 /만 더한 client_id":       "https://mcp.example.com/mcp/",
		"경로 없는 resource에 끝의 /만 더한 client_id": "https://api.example.net/",
		"issuer에서 끝의 /만 뺀 client_id":         "https://auth.example.com/tenant",
		"resource와 대소문자만 다른 client_id":       "https://MCP.example.com/mcp",
	} {
		t.Run(name+"는 이 서버의 주소가 아니다", func(t *testing.T) {
			assert.False(t, s.IsOwnIdentifier(id))
		})
	}
}

func TestSettingsFromEnvOptInScopes(t *testing.T) {
	t.Run("값이 없으면 선택 scope가 없고 scope는 기본값과 같다", func(t *testing.T) {
		setSettingsEnv(t, "", "", "")
		t.Setenv("CLIENT_ID_METADATA_OPT_IN_SCOPES", "")
		s, err := clientconfig.FromEnv()
		require.NoError(t, err)
		assert.Nil(t, s.OptInScopes)
		assert.Equal(t, clientconfig.Default(), s)
	})
	t.Run("쉼표로 나눈 선택 scope는 앞뒤 공백을 빼고 읽기, 쓰기 scope 뒤, offline_access 앞에 둔다", func(t *testing.T) {
		setSettingsEnv(t, "", "", "")
		t.Setenv("CLIENT_ID_METADATA_OPT_IN_SCOPES", "files:share, files:delete")
		s, err := clientconfig.FromEnv()
		require.NoError(t, err)
		assert.Equal(t, []string{"files:share", "files:delete"}, s.OptInScopes)
		assert.Equal(t, []string{"mcp:read", "mcp:write", "files:share", "files:delete"}, s.ResourceScopes())
		assert.Equal(t, []string{"mcp:read", "mcp:write", "files:share", "files:delete", "offline_access", "offline", "openid"}, s.Scope())
	})
	for name, c := range map[string]struct{ read, write, optIn string }{
		"빈 항목이 있는 목록":          {"", "", "files:share,"},
		"공백이 있는 항목":            {"", "", "files share"},
		"offline_access인 항목":   {"", "", "files:share,offline_access"},
		"openid인 항목":           {"", "", "openid"},
		"offline인 항목":          {"", "", "offline"},
		"기본값의 읽기 scope와 같은 항목": {"", "", "mcp:read"},
		"기본값의 쓰기 scope와 같은 항목": {"", "", "mcp:write"},
		"정한 쓰기 scope와 같은 항목":   {"files:read", "files:write", "files:write"},
		"두 번 적은 항목":            {"", "", "files:share,files:share"},
	} {
		t.Run("선택 scope가 "+name+"이면 오류를 반환한다", func(t *testing.T) {
			setSettingsEnv(t, "", c.read, c.write)
			t.Setenv("CLIENT_ID_METADATA_OPT_IN_SCOPES", c.optIn)
			_, err := clientconfig.FromEnv()
			require.Error(t, err)
		})
	}
}

func TestDocumentAge(t *testing.T) {
	t.Run("기간을 지정하지 않으면 유예 기간은 하루이고 일시적인 실패의 상한은 일주일이다", func(t *testing.T) {
		t.Setenv("CLIENT_ID_METADATA_FAILURE_GRACE", "")
		t.Setenv("CLIENT_ID_METADATA_MAX_STALE_AGE", "")
		s, err := clientconfig.FromEnv()
		require.NoError(t, err)
		assert.Equal(t, 24*time.Hour, s.FailureGrace)
		assert.Equal(t, 168*time.Hour, s.MaxStaleAge)
	})
	t.Run("유예 기간과 일시적인 실패의 상한을 같게 지정하면 두 값 모두 지정한 기간이다", func(t *testing.T) {
		t.Setenv("CLIENT_ID_METADATA_FAILURE_GRACE", "90m")
		t.Setenv("CLIENT_ID_METADATA_MAX_STALE_AGE", "90m")
		s, err := clientconfig.FromEnv()
		require.NoError(t, err)
		assert.Equal(t, 90*time.Minute, s.FailureGrace)
		assert.Equal(t, s.FailureGrace, s.MaxStaleAge)
	})
	for name, values := range map[string][2]string{
		"유예 시간이 0이면 시작하지 않는다":               {"0", "24h"},
		"일시적인 실패의 상한이 음수이면 시작하지 않는다":        {"1h", "-1h"},
		"기간으로 읽을 수 없는 값이면 시작하지 않는다":         {"1d", "168h"},
		"일시적인 실패의 상한이 유예 시간보다 짧으면 시작하지 않는다": {"3h", "2h"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("CLIENT_ID_METADATA_FAILURE_GRACE", values[0])
			t.Setenv("CLIENT_ID_METADATA_MAX_STALE_AGE", values[1])
			_, err := clientconfig.FromEnv()
			require.Error(t, err)
		})
	}
}
