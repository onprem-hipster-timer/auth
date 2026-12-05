package clientid_test

import (
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/clientid"
)

func TestFetchPerMinuteLimit(t *testing.T) {
	t.Run("1분 동안 상한만큼 다른 주소를 가져온 뒤의 주소는 요청하지 않고 다시 시도할 수 있는 연결 오류다", func(t *testing.T) {
		s := serve(t, nil)
		f := clientid.New(options(t, s, nil))
		for i := range clientid.MaxFetchesPerMinute {
			_, err := f.Fetch(t.Context(), docURL+strconv.Itoa(i))
			require.NoError(t, err, "%d번째", i+1)
		}
		_, err := f.Fetch(t.Context(), docURL)
		requireFailure(t, err, clientid.ReasonUnreachable, true)
		requests, _ := s.seen()
		assert.Len(t, requests, clientid.MaxFetchesPerMinute)
	})
}
