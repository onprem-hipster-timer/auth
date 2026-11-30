package policytest

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	extprocconfigv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/ext_proc/v3"
	extprocv3 "github.com/envoyproxy/go-control-plane/envoy/service/ext_proc/v3"

	"github.com/onprem-hipster-timer/auth/internal/policy"
)

func TestProcessCourierStatus(t *testing.T) {
	statuses := []struct {
		status string
		calls  int
	}{{"200", 1}, {"303", 1}, {"400", 0}, {"422", 0}, {"500", 0}}
	for _, s := range statuses {
		t.Run("복구 POST의 Kratos 응답 상태가 "+s.status+"일 때 courier를 "+map[int]string{0: "부르지 않는다", 1: "한 번 부른다"}[s.calls], func(t *testing.T) {
			courier := &fakeCourier{}
			stream := open(t, courier)
			resp := exchange(t, stream, requestHeaders("POST", "/identity/self-service/recovery?flow=a", formType, false))
			if resp.GetModeOverride().GetResponseHeaderMode() != extprocconfigv3.ProcessingMode_SEND {
				t.Fatalf("응답 헤더를 받지 않음: %v", resp)
			}
			if resp = exchange(t, stream, responseHeaders(s.status)); resp.GetResponseHeaders() == nil {
				t.Fatalf("응답을 내보내지 않음: %v", resp)
			}
			if courier.count() != s.calls {
				t.Fatalf("courier 호출 %d번", courier.count())
			}
		})
	}
	paths := []struct {
		name, method, path string
	}{
		{"인증 GET은", "GET", "/identity/self-service/verification?flow=a&code=1"},
		{"설정 PUT은", "PUT", "/identity/self-service/settings?flow=a"},
		{"로그아웃 DELETE는", "DELETE", "/identity/self-service/logout/api"},
		{"끝에 슬래시가 붙은 복구 POST는", "POST", "/identity/self-service/recovery/"},
		{"대문자가 섞인 복구 POST는", "POST", "/identity/self-service/Recovery"},
	}
	for _, p := range paths {
		t.Run(p.name+" 응답 헤더를 받지 않는다", func(t *testing.T) {
			stream := open(t, &fakeCourier{})
			resp := exchange(t, stream, requestHeaders(p.method, p.path, formType, true))
			if resp.GetModeOverride().GetResponseHeaderMode() != extprocconfigv3.ProcessingMode_DEFAULT {
				t.Fatalf("응답 헤더를 받음: %v", resp)
			}
		})
	}
}

func TestProcessCourierRefused(t *testing.T) {
	t.Run("응답 헤더를 받지 않은 로그인 POST에 응답 헤더가 와도 courier를 부르지 않는다", func(t *testing.T) {
		courier := &fakeCourier{}
		stream := open(t, courier)
		exchange(t, stream, requestHeaders("POST", "/identity/self-service/login?flow=a", formType, true))
		if resp := exchange(t, stream, responseHeaders("200")); resp.GetResponseHeaders() == nil {
			t.Fatalf("응답을 내보내지 않음: %v", resp)
		}
		if courier.count() != 0 {
			t.Fatalf("courier 호출 %d번", courier.count())
		}
	})
	t.Run("쿼리 문자열로 거절한 복구 POST는 응답 헤더가 와도 courier를 부르지 않는다", func(t *testing.T) {
		courier := &fakeCourier{}
		stream := open(t, courier)
		assertUnreadableBody(t, exchange(t, stream, requestHeaders("POST", "/identity/self-service/recovery?flow=a&email=x", formType, true)))
		exchange(t, stream, responseHeaders("200"))
		if courier.count() != 0 {
			t.Fatalf("courier 호출 %d번", courier.count())
		}
	})
	t.Run("본문으로 거절한 소셜 가입 POST는 응답 헤더가 와도 courier를 부르지 않는다", func(t *testing.T) {
		courier := &fakeCourier{}
		stream := open(t, courier)
		exchange(t, stream, requestHeaders("POST", "/identity/self-service/registration?flow=a", jsonType, false))
		assertUnreadableBody(t, exchange(t, stream, requestBody(`{"method":`)))
		exchange(t, stream, responseHeaders("200"))
		if courier.count() != 0 {
			t.Fatalf("courier 호출 %d번", courier.count())
		}
	})
}

func TestProcessCourierFailure(t *testing.T) {
	t.Run("courier가 실패해도 응답은 그대로 내보낸다", func(t *testing.T) {
		courier := &fakeCourier{err: errors.New("실패")}
		stream := open(t, courier)
		exchange(t, stream, requestHeaders("POST", "/identity/self-service/verification", formType, true))
		resp := exchange(t, stream, responseHeaders("200"))
		if resp.GetResponseHeaders() == nil || resp.GetResponseHeaders().GetResponse() != nil {
			t.Fatalf("응답을 바꿈: %v", resp)
		}
		if courier.count() != 1 {
			t.Fatalf("courier 호출 %d번", courier.count())
		}
	})
	t.Run("courier가 늦으면 끝날 때까지 응답을 내보내지 않는다", func(t *testing.T) {
		courier := &fakeCourier{release: make(chan struct{})}
		stream := open(t, courier)
		exchange(t, stream, requestHeaders("POST", "/identity/self-service/verification?flow=a", formType, true))
		if err := stream.Send(responseHeaders("200")); err != nil {
			t.Fatal(err)
		}
		got := make(chan *extprocv3.ProcessingResponse, 1)
		go func() {
			resp, _ := stream.Recv()
			got <- resp
		}()
		select {
		case resp := <-got:
			t.Fatalf("courier가 끝나기 전에 답함: %v", resp)
		case <-time.After(300 * time.Millisecond):
		}
		close(courier.release)
		select {
		case resp := <-got:
			if resp.GetResponseHeaders() == nil {
				t.Fatalf("응답을 내보내지 않음: %v", resp)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("courier가 끝난 뒤에도 답하지 않음")
		}
	})
}

type hookRequest struct {
	method, path, contentType, key, body string
}

// hookAt은 기록용 서버의 path로 보내는 MailSubmitHook과, 서버가 받은 요청을 돌려주는 함수다.
func hookAt(t *testing.T, path, header string, handler http.HandlerFunc) (*policy.MailSubmitHook, func() []hookRequest) {
	t.Helper()
	var mu sync.Mutex
	var got []hookRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		got = append(got, hookRequest{r.Method, r.URL.Path, r.Header.Get("Content-Type"), r.Header.Get("X-Hook-Key"), string(body)})
		mu.Unlock()
		handler(w, r)
	}))
	t.Cleanup(server.Close)
	url := ""
	if path != "" {
		url = server.URL + path
	}
	h, err := policy.NewMailSubmitHook(url, header)
	if err != nil {
		t.Fatal(err)
	}
	return h, func() []hookRequest {
		mu.Lock()
		defer mu.Unlock()
		return append([]hookRequest(nil), got...)
	}
}

func ok(http.ResponseWriter, *http.Request) {}

// assertHookKey는 헤더 설정 header로 만든 MailSubmitHook이 요청 하나를 보내고 X-Hook-Key가 want인지 검사한다.
func assertHookKey(t *testing.T, header, want string) {
	t.Helper()
	h, got := hookAt(t, "/mail", header, ok)
	if err := h.Start(t.Context()); err != nil || len(got()) != 1 || got()[0].key != want {
		t.Fatalf("err=%v, 요청 %+v", err, got())
	}
}

func TestMailSubmitHook(t *testing.T) {
	t.Run("URL이 있으면 그 URL로 본문 {}인 JSON POST를 한 번 보내고 헤더를 붙인다", func(t *testing.T) {
		h, got := hookAt(t, "/mail", "X-Hook-Key: k1", ok)
		if err := h.Start(t.Context()); err != nil {
			t.Fatal(err)
		}
		want := hookRequest{"POST", "/mail", "application/json", "k1", "{}"}
		if g := got(); len(g) != 1 || g[0] != want {
			t.Fatalf("요청이 다름: %+v", g)
		}
	})
	t.Run("헤더 설정이 없으면 헤더를 붙이지 않는다", func(t *testing.T) {
		assertHookKey(t, "", "")
	})
	t.Run("URL이 비어 있으면 아무 요청도 보내지 않는다", func(t *testing.T) {
		h, got := hookAt(t, "", "X-Hook-Key: k1", ok)
		if err := h.Start(t.Context()); err != nil || len(got()) != 0 {
			t.Fatalf("err=%v, 요청 %d개", err, len(got()))
		}
	})
}

func TestMailSubmitHookHeader(t *testing.T) {
	for _, header := range []string{"X-Hook-Key", ": k1", "  : k1"} {
		t.Run("헤더 설정 "+header+"은 이름이나 콜론이 없어 오류다", func(t *testing.T) {
			if _, err := policy.NewMailSubmitHook("http://127.0.0.1/", header); err == nil {
				t.Fatal("오류가 아님")
			}
		})
	}
	t.Run("헤더 값의 앞뒤 공백은 떼고 보낸다", func(t *testing.T) {
		assertHookKey(t, "  X-Hook-Key :  k 2  ", "k 2")
	})
}
