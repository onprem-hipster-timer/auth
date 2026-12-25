//go:build integration

package integration

import (
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// tokenFailureLimit은 키를 받지 못한 토큰 요청이 끝나야 하는 시간이다. Hydra는 키 요청을 세 번 보내고 사이에 3초쯤 기다린다.
const tokenFailureLimit = 3*layout.ClientKeysTimeout + 6*time.Second

// kid는 실행할 때마다 다르다. Hydra는 가져온 키를 kid로 기억한다.
func TestEnvoyWithFeaturesHydraClientIDMetadataKeys(t *testing.T) {
	keys := startKeysServer(t)
	proxy := startRealSmokescreen(t)
	c := newKeysClient(t, "keys-client", keysHost, "/jwks.json")
	_, subject := newNamedMember(t, "회원")
	first, second := newSigner(t, rand.Text()), newSigner(t, rand.Text())
	keys.publish(t, "/jwks.json", first, 0)

	t.Run("게시한 키로 서명하면 토큰을 받아 갱신하고 Hydra는 프록시를 거친 연결 하나로 키를 한 번만 가져온다", func(t *testing.T) {
		resp := c.redeem(t, subject, first)
		require.Equal(t, 200, resp.status, "토큰 응답: %s", resp.body)
		var got tokens
		require.NoError(t, json.Unmarshal([]byte(resp.body), &got))
		refreshed := tokenRequest(t, c.signed(t, first, url.Values{"grant_type": {"refresh_token"},
			"refresh_token": {got.RefreshToken}, "client_id": {c.id}}))
		require.Equal(t, 200, refreshed.status, "갱신 응답: %s", refreshed.body)
		conns, requests := keys.took()
		require.Equal(t, 1, conns)
		require.Equal(t, []string{keysHost + " GET /jwks.json"}, requests)
		require.Equal(t, []string{"CONNECT " + keysHost + ".:443"}, proxy.took())
	})
	t.Run("키를 가져온 뒤에는 키 서버와의 연결을 닫는다", func(t *testing.T) {
		require.Eventually(t, func() bool { return keys.opened() == 0 }, 5*time.Second, 50*time.Millisecond)
	})
	t.Run("새 kid의 키를 게시하면 다음 토큰 요청에서 키를 다시 가져와 토큰을 준다", func(t *testing.T) {
		keys.publish(t, "/jwks.json", second, 0)
		resp := c.redeem(t, subject, second)
		require.Equal(t, 200, resp.status, "토큰 응답: %s", resp.body)
		conns, _ := keys.took()
		require.Equal(t, 1, conns)
		require.Equal(t, []string{"CONNECT " + keysHost + ".:443"}, proxy.took())
	})
	t.Run("프록시가 멈추면 토큰 요청이 실패하고 키 서버는 연결을 받지 않는다", func(t *testing.T) {
		stopSmokescreen(t)
		started := time.Now()
		resp := c.redeem(t, subject, newSigner(t, rand.Text()))
		require.Equal(t, 500, resp.status, "토큰 응답: %s", resp.body)
		require.Less(t, time.Since(started), tokenFailureLimit)
		conns, _ := keys.took()
		require.Zero(t, conns)
	})
}

func TestEnvoyWithFeaturesHydraClientIDMetadataKeysAddress(t *testing.T) {
	keys := startKeysServer(t)
	proxy := startRealSmokescreen(t)
	_, subject := newNamedMember(t, "회원")
	key := newSigner(t, rand.Text())

	t.Run("jwks_uri의 443이 아닌 포트와 쿼리는 그대로 키 서버에 닿는다", func(t *testing.T) {
		keys.publish(t, "/a b/../jwks", key, 0)
		c := newKeysClient(t, "keys-port", keysHost, ":8443/a%20b/../jwks?tenant=x%2Fy&u=https://z/")
		resp := c.redeem(t, subject, key)
		require.Equal(t, 200, resp.status, "토큰 응답: %s", resp.body)
		_, requests := keys.took()
		require.Equal(t, []string{keysHost + ":8443 GET /a%20b/../jwks?tenant=x%2Fy&u=https://z/"}, requests)
		require.Equal(t, []string{"CONNECT " + keysHost + ".:8443"}, proxy.took())
	})
	t.Run("jwks_uri가 다른 호스트로 리다이렉트하면 그 호스트에 요청하지 않고 토큰 요청이 실패한다", func(t *testing.T) {
		keys.publish(t, "/target.json", key, 0)
		keys.handle("/moved", func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "https://"+otherKeysHost+"/target.json", http.StatusFound)
		})
		c := newKeysClient(t, "keys-moved", keysHost, "/moved")
		resp := c.redeem(t, subject, key)
		require.Equal(t, 500, resp.status, "토큰 응답: %s", resp.body)
		conns, requests := keys.took()
		require.NotEmpty(t, requests)
		for _, r := range requests {
			require.Equal(t, keysHost+" GET /moved", r)
		}
		targets := proxy.took()
		require.NotContains(t, strings.Join(targets, " "), otherKeysHost)
		require.Len(t, targets, conns, "프록시를 거치지 않은 연결")
	})
	t.Run("jwks_uri의 호스트가 프록시가 연결하지 않는 주소이면 키 서버는 연결을 받지 않고 토큰 요청이 실패한다", func(t *testing.T) {
		keys.publish(t, "/refused.json", key, 0)
		c := newKeysClient(t, "keys-refused", refusedKeysHost, ":9443/refused.json")
		resp := c.redeem(t, subject, key)
		require.Equal(t, 500, resp.status, "토큰 응답: %s", resp.body)
		conns, _ := keys.took()
		require.Zero(t, conns)
		require.Contains(t, proxy.took(), "CONNECT "+refusedKeysHost+".:9443")
	})
}

func TestEnvoyWithFeaturesHydraClientIDMetadataKeysLimits(t *testing.T) {
	keys := startKeysServer(t)
	startRealSmokescreen(t)
	_, subject := newNamedMember(t, "회원")
	key := newSigner(t, rand.Text())
	stall := func(before string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(before))
			_ = http.NewResponseController(w).Flush()
			<-r.Context().Done()
		}
	}

	t.Run("키 집합이 32 KiB보다 조금 작으면 토큰을 준다", func(t *testing.T) {
		keys.publish(t, "/large.json", key, layout.ClientKeysMaxBytes-1024)
		resp := newKeysClient(t, "keys-large", keysHost, "/large.json").redeem(t, subject, key)
		require.Equal(t, 200, resp.status, "토큰 응답: %s", resp.body)
	})
	keys.publish(t, "/oversized.json", key, layout.ClientKeysMaxBytes)
	keys.publish(t, "/gzip.json", key, 4*layout.ClientKeysMaxBytes)
	keys.compress(t, "/gzip.json")
	keys.handle("/later.json", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Retry-After", "3600")
		w.WriteHeader(http.StatusServiceUnavailable)
	})
	keys.handle("/silent.json", func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() })
	keys.handle("/partial.json", stall(`{"keys":[`))
	for name, path := range map[string]string{
		"32 KiB를 넘으면": "/oversized.json", "답하지 않으면": "/silent.json", "본문을 보내다 멈추면": "/partial.json",
		"요청하지 않은 gzip이면": "/gzip.json", "Retry-After가 3600인 503이면": "/later.json",
	} {
		t.Run("키 서버의 응답이 "+name+" 토큰 요청은 정한 시간 안에 실패한다", func(t *testing.T) {
			c := newKeysClient(t, "keys-"+strings.TrimSuffix(path[1:], ".json"), keysHost, path)
			a := newMetadataAuthorization(t, c.id, metadataCallback)
			code := codeOf(t, a.location(t, newBrowser(t), subject), metadataCallback)
			started := time.Now()
			resp := tokenRequest(t, c.signed(t, key, a.tokenForm(code)))
			require.NoError(t, resp.err)
			require.Equal(t, 500, resp.status, "토큰 응답: %s", resp.body)
			require.Less(t, time.Since(started), tokenFailureLimit)
		})
	}
}
