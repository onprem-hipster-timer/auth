//go:build integration

package integration

import (
	"crypto/rand"
	"net/http"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/clientid"
)

// keysAgent는 Hydra가 키 요청에 보내는 User-Agent다.
const keysAgent = "Go-http-client/1.1"

// fetchThrough는 클라이언트 정보 리스너에 agent로 https://<target>을 요청한 응답의 상태와 Retry-After다. 응답이 없으면 0이다.
func fetchThrough(t *testing.T, target, agent string) (status int, retryAfter string) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, clientid.Listener()+"/"+target, http.NoBody)
	if !assert.NoError(t, err) {
		return 0, ""
	}
	req.Header.Set("User-Agent", agent)
	resp, err := client.Do(req)
	if !assert.NoError(t, err) {
		return 0, ""
	}
	defer func() { _ = resp.Body.Close() }()
	return resp.StatusCode, resp.Header.Get("Retry-After")
}

// refillKeysLimit은 앞의 요청이 쓴 키 요청 상한이 다시 찰 때까지 기다린다.
func refillKeysLimit() { time.Sleep(1100 * time.Millisecond) }

func TestEnvoyWithFeaturesHydraClientIDMetadataKeysRate(t *testing.T) {
	site := startKeysServer(t)
	startRealSmokescreen(t)
	key := newSigner(t, rand.Text())
	site.publish(t, "/jwks.json", key, 0)
	c := newKeysClient(t, "keys-rate", keysHost, "/jwks.json")

	t.Run("한 호스트의 키 요청은 초당 2개를 넘으면 429로 답하고 다른 호스트의 키 요청과 문서 요청은 전달한다", func(t *testing.T) {
		refillKeysLimit()
		site.took()
		for _, want := range []int{200, 200, 429, 429, 429} {
			status, retryAfter := fetchThrough(t, keysHost+"/jwks.json", keysAgent)
			require.Equal(t, want, status)
			require.Equal(t, want == 429, retryAfter == "1")
		}
		_, requests := site.took()
		require.Len(t, requests, 2)
		status, _ := fetchThrough(t, otherKeysHost+"/jwks.json", keysAgent)
		require.Equal(t, 200, status)
		status, _ = fetchThrough(t, keysHost+"/jwks.json", clientid.UserAgent)
		require.Equal(t, 200, status)
	})
	t.Run("호스트가 달라도 키 요청은 합해서 초당 4개를 넘으면 429로 답하고 문서 요청은 전달한다", func(t *testing.T) {
		refillKeysLimit()
		for i, limited := range []bool{false, false, false, false, true, true} {
			status, _ := fetchThrough(t, refusedKeysHost+":"+strconv.Itoa(9001+i)+"/jwks.json", keysAgent)
			require.Equal(t, limited, status == 429, "%d번째 응답: %d", i+1, status)
		}
		status, _ := fetchThrough(t, keysHost+"/jwks.json", clientid.UserAgent)
		require.Equal(t, 200, status)
	})
	t.Run("상한에 닿은 키 요청은 Hydra가 다시 보내 토큰을 준다", func(t *testing.T) {
		_, subject := newNamedMember(t, "회원")
		a := newMetadataAuthorization(t, c.id, metadataCallback)
		form := c.signed(t, key, a.tokenForm(codeOf(t, a.location(t, newBrowser(t), subject), metadataCallback)))
		refillKeysLimit()
		for range 2 {
			fetchThrough(t, keysHost+"/jwks.json", keysAgent)
		}
		started := time.Now()
		resp := tokenRequest(t, form)
		require.GreaterOrEqual(t, time.Since(started), time.Second, "상한에 닿지 않은 키 요청")
		require.Equal(t, 200, resp.status, "토큰 응답: %s", resp.body)
	})
}

func TestEnvoyWithFeaturesHydraClientIDMetadataKeysTunnels(t *testing.T) {
	site := startKeysServer(t)
	startRealSmokescreen(t)
	startClientIDPolicyWith(t, clientid.Listener())
	site.handle("/silent.json", func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() })
	site.handle("/client.json", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })

	t.Run("답하지 않는 키 서버들에 키 요청이 몰려도 문서 요청은 전달한다", func(t *testing.T) {
		refillKeysLimit()
		var wg sync.WaitGroup
		targets := []string{keysHost, otherKeysHost, keysHost + ":8443", otherKeysHost + ":8443"}
		var statuses []int
		for i := range 80 {
			wg.Go(func() { fetchThrough(t, targets[i%len(targets)]+"/silent.json", keysAgent) })
			time.Sleep(50 * time.Millisecond)
			if i%10 == 9 {
				status, _ := fetchThrough(t, keysHost+"/client.json", clientid.UserAgent)
				statuses = append(statuses, status)
			}
		}
		wg.Wait()
		require.Equal(t, []int{200, 200, 200, 200, 200, 200, 200, 200}, statuses)
	})
}
