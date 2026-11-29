package policy

import (
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

type recorded struct {
	method, path, flavor, auth, body string
}

// courierAt은 메타데이터 서버와 Cloud Run API를 대신하는 서버로 요청을 보내는 JobCourier다
func courierAt(t *testing.T, job string, handler func(w http.ResponseWriter, r *http.Request)) (*JobCourier, func() []recorded) {
	t.Helper()
	var mu sync.Mutex
	var got []recorded
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		got = append(got, recorded{r.Method, r.URL.Path, r.Header.Get("Metadata-Flavor"), r.Header.Get("Authorization"), string(body)})
		mu.Unlock()
		handler(w, r)
	}))
	t.Cleanup(server.Close)
	c := NewJobCourier(job)
	c.tokenURL = server.URL + "/token"
	c.runAPI = server.URL + "/v2"
	return c, func() []recorded {
		mu.Lock()
		defer mu.Unlock()
		return append([]recorded(nil), got...)
	}
}

func okHandler(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/token" {
		_, _ = w.Write([]byte(`{"access_token":"tok","expires_in":3599}`))
	}
}

func TestJobCourier(t *testing.T) {
	t.Run("잡 이름이 있으면 메타데이터 토큰을 받아 잡의 :run을 부른다", func(t *testing.T) {
		c, got := courierAt(t, "projects/p/locations/r/jobs/kratos-courier", okHandler)
		if err := c.Start(t.Context()); err != nil {
			t.Fatal(err)
		}
		want := []recorded{
			{"GET", "/token", "Google", "", ""},
			{"POST", "/v2/projects/p/locations/r/jobs/kratos-courier:run", "", "Bearer tok", "{}"},
		}
		if g := got(); len(g) != 2 || g[0] != want[0] || g[1] != want[1] {
			t.Fatalf("요청이 다름: %+v", g)
		}
	})
	t.Run("잡 이름이 비어 있으면 아무 요청도 보내지 않는다", func(t *testing.T) {
		c, got := courierAt(t, "", okHandler)
		if err := c.Start(t.Context()); err != nil || len(got()) != 0 {
			t.Fatalf("err=%v, 요청 %d개", err, len(got()))
		}
	})
	t.Run("토큰 응답이 2xx가 아니면 실패하고 :run을 부르지 않는다", func(t *testing.T) {
		c, got := courierAt(t, "jobs/j", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusInternalServerError) })
		if err := c.Start(t.Context()); err == nil || len(got()) != 1 {
			t.Fatalf("err=%v, 요청 %d개", err, len(got()))
		}
	})
	t.Run("토큰 응답에 access_token이 없으면 실패하고 :run을 부르지 않는다", func(t *testing.T) {
		c, got := courierAt(t, "jobs/j", func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(`{}`)) })
		if err := c.Start(t.Context()); err == nil || len(got()) != 1 {
			t.Fatalf("err=%v, 요청 %d개", err, len(got()))
		}
	})
	t.Run(":run 응답이 리다이렉트면 따라가지 않고 실패한다", func(t *testing.T) {
		c, got := courierAt(t, "jobs/j", func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/token" {
				okHandler(w, r)
				return
			}
			http.Redirect(w, r, "/elsewhere", http.StatusFound)
		})
		if err := c.Start(t.Context()); err == nil || len(got()) != 2 {
			t.Fatalf("err=%v, 요청 %d개", err, len(got()))
		}
	})
	t.Run("기다리는 시간의 상한은 10초다", func(t *testing.T) {
		if got := NewJobCourier("jobs/j").timeout; got != 10*time.Second {
			t.Fatalf("상한 %s", got)
		}
	})
	t.Run("상한 안에 끝나지 않으면 상한이 지난 뒤 실패한다", func(t *testing.T) {
		c, _ := courierAt(t, "jobs/j", func(w http.ResponseWriter, r *http.Request) { <-r.Context().Done() })
		c.timeout = 300 * time.Millisecond
		started := time.Now()
		err := c.Start(t.Context())
		elapsed := time.Since(started)
		if err == nil || elapsed < c.timeout || elapsed > c.timeout+2*time.Second {
			t.Fatalf("err=%v, %s 걸림", err, elapsed)
		}
	})
}
