package clientid_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/clientid"
)

const (
	keysHost = "keys.example.com"
	keysURL  = "https://" + keysHost + "/jwks.json"
)

func TestCheckKeysHost(t *testing.T) {
	for name, addrs := range map[string][]string{
		"사설 IPv4 주소": {"10.0.0.1"}, "링크 로컬 주소": {"169.254.10.10"}, "루프백 주소": {"127.0.0.1"},
		"사설 IPv6 주소": {"fc00::1"}, "받지 않는 여러 주소": {"192.168.0.1", "::1"},
	} {
		t.Run("jwks_uri의 호스트가 "+name+"로만 풀리면 연결하지 않고 다시 시도할 수 없는 실패다", func(t *testing.T) {
			s, p := serve(t, nil), startProxy(t, nil)
			opts := options(t, s, map[string][]string{keysHost: addrs})
			opts.AllowLoopback, opts.Proxy = false, p.Addr().String()
			requireFailure(t, clientid.New(opts).CheckKeysHost(t.Context(), keysURL), clientid.ReasonKeysHost, false)
			conns, _ := p.seen()
			assert.Zero(t, conns)
		})
	}
	t.Run("jwks_uri의 호스트를 풀지 못하면 다시 시도할 수 있는 실패다", func(t *testing.T) {
		opts := options(t, serve(t, nil), map[string][]string{docHost: {"127.0.0.1"}})
		requireFailure(t, clientid.New(opts).CheckKeysHost(t.Context(), keysURL), clientid.ReasonKeysHost, true)
	})
	for _, uri := range []string{
		keysURL, "https://" + keysHost, "https://" + keysHost + ":8443/jwks?tenant=a", "https://Keys.Example.COM/jwks.json",
	} {
		t.Run(uri+"의 호스트에 받는 주소가 하나라도 있으면 연결하지 않고 받는다", func(t *testing.T) {
			s, p := serve(t, nil), startProxy(t, nil)
			opts := options(t, s, map[string][]string{keysHost: {"10.0.0.1", "8.8.8.8"}})
			opts.AllowLoopback, opts.Proxy = false, p.Addr().String()
			require.NoError(t, clientid.New(opts).CheckKeysHost(t.Context(), uri))
			conns, _ := p.seen()
			assert.Zero(t, conns)
		})
	}
	t.Run("CLIENT_ID_METADATA_RESOLVER가 있으면 jwks_uri의 호스트도 그 주소로만 묻는다", func(t *testing.T) {
		var asked []string
		d := serveDoH(t, map[string][]string{keysHost: {"8.8.8.8"}}, http.StatusOK)
		require.NoError(t, clientid.New(dohOptions(t, serve(t, nil), d, &asked)).CheckKeysHost(t.Context(), keysURL))
		assert.ElementsMatch(t, []string{keysHost + ".", keysHost + "."}, d.seen())
		assert.NotContains(t, asked, keysHost+".")
	})
}
