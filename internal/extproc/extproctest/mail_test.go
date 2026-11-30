package extproctest

import (
	"errors"
	"testing"
	"time"

	extprocconfigv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/ext_proc/v3"
	extprocv3 "github.com/envoyproxy/go-control-plane/envoy/service/ext_proc/v3"
	"github.com/stretchr/testify/require"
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
			require.Equal(t, extprocconfigv3.ProcessingMode_SEND, resp.GetModeOverride().GetResponseHeaderMode(), "응답 헤더를 받지 않음: %v", resp)
			resp = exchange(t, stream, responseHeaders(s.status))
			require.NotNil(t, resp.GetResponseHeaders(), "응답을 내보내지 않음: %v", resp)
			require.Equal(t, s.calls, courier.count(), "courier 호출 횟수")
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
			resp := exchange(t, stream, requestHeaders(p.method, p.path, formType, p.method == "GET"))
			require.NotNil(t, resp.GetRequestHeaders(), "넘기지 않음: %v", resp)
			require.Equal(t, extprocconfigv3.ProcessingMode_DEFAULT, resp.GetModeOverride().GetResponseHeaderMode(), "응답 헤더를 받음: %v", resp)
		})
	}
}

func TestProcessCourierRefused(t *testing.T) {
	t.Run("응답 헤더를 받지 않은 로그인 POST에 응답 헤더가 와도 courier를 부르지 않는다", func(t *testing.T) {
		courier := &fakeCourier{}
		stream := open(t, courier)
		submitForm(t, stream, "POST", "/identity/self-service/login?flow=a", "203.0.113.1")
		resp := exchange(t, stream, responseHeaders("200"))
		require.NotNil(t, resp.GetResponseHeaders(), "응답을 내보내지 않음: %v", resp)
		require.Zero(t, courier.count(), "courier 호출 횟수")
	})
	t.Run("본문 없는 인증 POST는 요청 헤더 단계에서 400 invalid_method로 답하고 응답 헤더가 와도 courier를 부르지 않는다", func(t *testing.T) {
		courier := &fakeCourier{}
		stream := open(t, courier)
		assertInvalidMethod(t, exchange(t, stream, requestHeaders("POST", "/identity/self-service/verification?flow=a", formType, true)))
		exchange(t, stream, responseHeaders("200"))
		require.Zero(t, courier.count(), "courier 호출 횟수")
	})
	t.Run("쿼리 문자열에 flow 밖의 키가 있는 복구 POST는 본문을 받은 뒤 400 invalid_request_body로 답하고 응답 헤더가 와도 courier를 부르지 않는다", func(t *testing.T) {
		courier := &fakeCourier{}
		stream := open(t, courier)
		path := "/identity/self-service/recovery?flow=a&email=x"
		assertUnreadableBody(t, submitBody(t, stream, "POST", path, formType, validForm(path)))
		exchange(t, stream, responseHeaders("200"))
		require.Zero(t, courier.count(), "courier 호출 횟수")
	})
	t.Run("본문으로 거절한 소셜 가입 POST는 응답 헤더가 와도 courier를 부르지 않는다", func(t *testing.T) {
		courier := &fakeCourier{}
		stream := open(t, courier)
		exchange(t, stream, requestHeaders("POST", "/identity/self-service/registration?flow=a", jsonType, false))
		assertUnreadableBody(t, exchange(t, stream, requestBody(`{"method":`)))
		exchange(t, stream, responseHeaders("200"))
		require.Zero(t, courier.count(), "courier 호출 횟수")
	})
}

func TestProcessCourierFailure(t *testing.T) {
	t.Run("courier가 실패해도 응답은 그대로 내보낸다", func(t *testing.T) {
		courier := &fakeCourier{err: errors.New("실패")}
		stream := open(t, courier)
		submitForm(t, stream, "POST", "/identity/self-service/verification", "203.0.113.1")
		resp := exchange(t, stream, responseHeaders("200"))
		require.NotNil(t, resp.GetResponseHeaders(), "응답을 바꿈: %v", resp)
		require.Nil(t, resp.GetResponseHeaders().GetResponse(), "응답을 바꿈: %v", resp)
		require.Equal(t, 1, courier.count(), "courier 호출 횟수")
	})
	t.Run("courier가 늦으면 끝날 때까지 응답을 내보내지 않는다", func(t *testing.T) {
		courier := &fakeCourier{release: make(chan struct{})}
		stream := open(t, courier)
		submitForm(t, stream, "POST", "/identity/self-service/verification?flow=a", "203.0.113.1")
		require.NoError(t, stream.Send(responseHeaders("200")))
		got := make(chan *extprocv3.ProcessingResponse, 1)
		go func() {
			resp, _ := stream.Recv()
			got <- resp
		}()
		select {
		case resp := <-got:
			require.Fail(t, "courier가 끝나기 전에 답함", "%v", resp)
		case <-time.After(300 * time.Millisecond):
		}
		close(courier.release)
		select {
		case resp := <-got:
			require.NotNil(t, resp.GetResponseHeaders(), "응답을 내보내지 않음: %v", resp)
		case <-time.After(5 * time.Second):
			require.Fail(t, "courier가 끝난 뒤에도 답하지 않음")
		}
	})
}
