package oauthflow_test

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/onprem-hipster-timer/auth/internal/clientid/oauthflow"
)

func TestStatus(t *testing.T) {
	t.Run("다시 시도할 수 있는 실패는 503이고 그 밖의 오류는 400이다", func(t *testing.T) {
		assert.Equal(t, 503, oauthflow.Status(&oauthflow.Error{Transient: true}))
		assert.Equal(t, 400, oauthflow.Status(&oauthflow.Error{}))
		assert.Equal(t, 400, oauthflow.Status(errors.New("x")))
	})
}
