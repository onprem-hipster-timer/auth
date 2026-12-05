package policy

import (
	"context"
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/adapter/turnstile"
	"github.com/onprem-hipster-timer/auth/internal/config/layout"
	"github.com/onprem-hipster-timer/auth/internal/policy/internal/inspect"
)

func TestGuestSchemaHandlePattern(t *testing.T) {
	data, err := os.ReadFile("../../deploy/kratos/guest.schema.json")
	require.NoError(t, err)
	var schema struct {
		Properties struct {
			Traits struct {
				Properties struct {
					Handle struct {
						Pattern string `json:"pattern"`
					} `json:"handle"`
				} `json:"properties"`
			} `json:"traits"`
		} `json:"properties"`
	}
	require.NoError(t, json.Unmarshal(data, &schema))
	pattern := schema.Properties.Traits.Properties.Handle.Pattern
	t.Run("guest.schema.json의 traits.handle pattern은 게스트 handle 도메인 주소만 허용한다", func(t *testing.T) {
		require.Equal(t, `^[^@\s\x80-\x{10FFFF}]+@`+regexp.QuoteMeta(inspect.GuestHandleDomain)+`$`, pattern, "게스트 handle 도메인으로 만든 pattern")
		re := regexp.MustCompile(pattern)
		require.True(t, re.MatchString("a1@"+inspect.GuestHandleDomain), "pattern %q", pattern)
		require.False(t, re.MatchString("a1@example.com"), "pattern %q", pattern)
		require.False(t, re.MatchString("a1@x"+inspect.GuestHandleDomain), "pattern %q", pattern)
		require.False(t, re.MatchString("a1@"+inspect.GuestHandleDomain+".example.com"), "pattern %q", pattern)
	})
}

func TestTurnstileRefusal(t *testing.T) {
	t.Run("siteverify가 시간 상한 안에 답하지 않으면 503으로 답한다", func(t *testing.T) {
		siteverify := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { time.Sleep(500 * time.Millisecond) }))
		t.Cleanup(siteverify.Close)
		rules := &Rules{Guest: &Guest{SchemaID: "guest"}, Turnstile: turnstile.New(siteverify.URL, "test-secret")}
		r := &request{method: http.MethodPost, submitPath: layout.LoginSubmitPath, turnstileToken: "t", verify: true}
		ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
		defer cancel()
		resp := rules.turnstileRefusal(ctx, r)
		require.NotNil(t, resp)
		require.Equal(t, 503, resp.Status)
	})
}
