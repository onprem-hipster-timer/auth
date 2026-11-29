package policy

import (
	"encoding/json/v2"
	"os"
	"regexp"
	"testing"

	extprocv3 "github.com/envoyproxy/go-control-plane/envoy/service/ext_proc/v3"
)

// jsonString은 s를 JSON 문자열로 쓴 것이다.
func jsonString(s string) string {
	out, _ := json.Marshal(s)
	return string(out)
}

func assertAddressNotAccepted(t *testing.T, resp *extprocv3.ProcessingResponse) {
	t.Helper()
	immediate := resp.GetImmediateResponse()
	if immediate.GetStatus().GetCode() != 400 || string(immediate.GetBody()) != addressNotAcceptedJSON {
		t.Fatalf("400 address_not_accepted로 답하지 않음: %v", resp)
	}
}

func assertForwarded(t *testing.T, resp *extprocv3.ProcessingResponse) {
	t.Helper()
	if resp.GetRequestBody() == nil {
		t.Fatalf("넘기지 않음: %v", resp)
	}
}

// newGuestStreams는 sv를 siteverify로 쓰고 게스트 규칙을 켠 Server를 띄운다.
func newGuestStreams(t *testing.T, sv *siteverify, limiter *SubmitLimiter) func() extprocv3.ExternalProcessor_ProcessClient {
	t.Helper()
	return streams(t, &Server{Courier: &fakeCourier{}, Limiter: limiter, Guest: &Guest{SchemaID: "guest", Turnstile: newTurnstile(t, sv, testSecret)}})
}

// submitWith는 extra 헤더(이름, 값 쌍)를 붙여 203.0.113.1에서 제출 하나를 보내고 그 답을 돌려준다.
func submitWith(t *testing.T, stream extprocv3.ExternalProcessor_ProcessClient, method, path, contentType, body string, extra ...string) *extprocv3.ProcessingResponse {
	t.Helper()
	pairs := append([]string{":method", method, ":path", path, "content-type", contentType, "x-forwarded-for", "203.0.113.1"}, extra...)
	resp := exchange(t, stream, &extprocv3.ProcessingRequest{
		Request:    &extprocv3.ProcessingRequest_RequestHeaders{RequestHeaders: &extprocv3.HttpHeaders{Headers: headerMap(pairs...)}},
		Attributes: sourceAddress("127.0.0.1:40000"),
	})
	if resp.GetRequestHeaders() == nil {
		return resp
	}
	return exchange(t, stream, requestBody(body))
}

func assertGuestVerificationFailed(t *testing.T, resp *extprocv3.ProcessingResponse) {
	t.Helper()
	immediate := resp.GetImmediateResponse()
	if immediate.GetStatus().GetCode() != 403 || string(immediate.GetBody()) != guestVerificationFailedJSON {
		t.Fatalf("403 guest_verification_failed로 답하지 않음: %v", resp)
	}
}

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
