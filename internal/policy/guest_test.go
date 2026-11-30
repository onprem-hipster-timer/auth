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

	"github.com/onprem-hipster-timer/auth/internal/layout"
	"github.com/onprem-hipster-timer/auth/internal/turnstile"
)

func TestGuestSchemaHandlePattern(t *testing.T) {
	data, err := os.ReadFile("../../deploy/kratos/guest.schema.json")
	if err != nil {
		t.Fatal(err)
	}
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
	if err := json.Unmarshal(data, &schema); err != nil {
		t.Fatal(err)
	}
	pattern := schema.Properties.Traits.Properties.Handle.Pattern
	t.Run("guest.schema.json의 traits.handle pattern은 guestHandleDomain 주소만 허용한다", func(t *testing.T) {
		if want := `^[^@\s]+@` + regexp.QuoteMeta(guestHandleDomain) + `$`; pattern != want {
			t.Fatalf("pattern %q, guestHandleDomain으로 만든 값 %q", pattern, want)
		}
		re := regexp.MustCompile(pattern)
		if !re.MatchString("a1@"+guestHandleDomain) || re.MatchString("a1@example.com") || re.MatchString("a1@x"+guestHandleDomain) ||
			re.MatchString("a1@"+guestHandleDomain+".example.com") {
			t.Fatalf("pattern %q", pattern)
		}
	})
}

func TestTurnstileRefusal(t *testing.T) {
	t.Run("siteverify가 시간 상한 안에 답하지 않으면 503으로 답한다", func(t *testing.T) {
		siteverify := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { time.Sleep(500 * time.Millisecond) }))
		t.Cleanup(siteverify.Close)
		s := &Server{Guest: &Guest{SchemaID: "guest", Turnstile: turnstile.New(siteverify.URL, "test-secret")}}
		r := &request{method: http.MethodPost, submitPath: layout.LoginSubmitPath, turnstileToken: "t", guest: true}
		ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
		defer cancel()
		if resp := s.turnstileRefusal(ctx, r); resp.GetImmediateResponse().GetStatus().GetCode() != 503 {
			t.Fatalf("응답: %v", resp)
		}
	})
}
