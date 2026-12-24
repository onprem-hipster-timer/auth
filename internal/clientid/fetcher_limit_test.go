package clientid_test

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/clientid"
)

// limitHost는 i번째 문서 호스트다. 도메인 하나에 MaxFetchesPerDomainPerMinute개씩 둔다.
func limitHost(i int) string {
	return fmt.Sprintf("c%d.example%d.com", i, i/clientid.MaxFetchesPerDomainPerMinute)
}

func TestFetchPerMinuteLimit(t *testing.T) {
	t.Run("1분 동안 상한만큼 여러 도메인의 주소를 가져온 뒤의 주소는 요청하지 않고 다시 시도할 수 있는 연결 오류다", func(t *testing.T) {
		var hosts []string
		for i := range clientid.MaxFetchesPerMinute + 1 {
			hosts = append(hosts, limitHost(i))
		}
		s := serve(t, nil)
		f := clientid.New(options(s))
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
		s := serve(t, nil)
		f := clientid.New(options(s))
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
		s := serve(t, nil)
		f := clientid.New(options(s))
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
		f := clientid.New(options(serve(t, nil)))
		f.Trusted = func(string) bool { return true }
		for i := range clientid.MaxFetchesPerDomainPerMinute {
			_, err := f.Fetch(t.Context(), "https://"+hosts[i]+"/c")
			require.NoError(t, err, "%d번째", i+1)
		}
		_, err := f.Fetch(t.Context(), "https://"+hosts[clientid.MaxFetchesPerDomainPerMinute]+"/c")
		requireFailure(t, err, clientid.ReasonUnreachable, true)
	})
}
