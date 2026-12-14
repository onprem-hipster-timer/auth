package doh_test

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/net/dns/dnsmessage"

	"github.com/onprem-hipster-timer/auth/internal/clientid/internal/doh"
)

func TestLookupFailedAnswer(t *testing.T) {
	for name, r := range map[string]reply{
		"SERVFAIL로 답하면": func(_ dnsmessage.Question, m *dnsmessage.Message) { m.RCode = dnsmessage.RCodeServerFailure },
		"REFUSED로 답하면":  func(_ dnsmessage.Question, m *dnsmessage.Message) { m.RCode = dnsmessage.RCodeRefused },
		"AAAA 질의에만 SERVFAIL로 답하면": func(q dnsmessage.Question, m *dnsmessage.Message) {
			if q.Type == dnsmessage.TypeAAAA {
				m.RCode = dnsmessage.RCodeServerFailure
				return
			}
			addresses("192.0.2.10")(q, m)
		},
		"응답의 ID가 질의와 다르면": func(q dnsmessage.Question, m *dnsmessage.Message) {
			m.ID = 1
			addresses("192.0.2.10", "2001:db8::10")(q, m)
		},
		"응답의 질문 이름이 질의와 다르면": func(q dnsmessage.Question, m *dnsmessage.Message) {
			m.Questions[0].Name = dnsmessage.MustNewName("other.example.com.")
			m.Answers = addressRecords("other.example.com.", q.Type, "192.0.2.10", "2001:db8::10")
		},
		"응답의 질문 타입이 질의와 다르면": func(q dnsmessage.Question, m *dnsmessage.Message) {
			m.Questions[0].Type = dnsmessage.TypeMX
			addresses("192.0.2.10", "2001:db8::10")(q, m)
		},
		"응답에 질문이 없으면": func(q dnsmessage.Question, m *dnsmessage.Message) {
			m.Questions = nil
			addresses("192.0.2.10", "2001:db8::10")(q, m)
		},
		"응답 표시가 없으면": func(q dnsmessage.Question, m *dnsmessage.Message) {
			m.Response = false
			addresses("192.0.2.10", "2001:db8::10")(q, m)
		},
	} {
		t.Run(name+" 주소가 없다는 답이 아닌 실패다", func(t *testing.T) {
			_, err := lookup(t, serveDNS(t, r).Server)
			requireFailed(t, err)
		})
	}
	t.Run("잘린(TC) 응답은 다른 방법으로 다시 묻지 않고 실패다", func(t *testing.T) {
		s := serveDNS(t, func(q dnsmessage.Question, m *dnsmessage.Message) {
			m.Truncated = true
			addresses("192.0.2.10", "2001:db8::10")(q, m)
		})
		_, err := lookup(t, s.Server)
		requireFailed(t, err)
		requests, _, _ := s.seen()
		assert.Len(t, requests, 2)
	})
}

// raw는 질의마다 status, contentType, body로 답하는 서버다.
func raw(t *testing.T, status int, contentType string, body []byte) *dohServer {
	t.Helper()
	return serveHTTP(t, func(w http.ResponseWriter, _ dnsmessage.Header, _ dnsmessage.Question) {
		w.Header().Set("Content-Type", contentType)
		w.WriteHeader(status)
		_, _ = w.Write(body)
	})
}

// padded는 질의 q에 주소 하나로 답하는 응답에 바이트를 붙여 size바이트로 만든다.
func padded(t *testing.T, q dnsmessage.Question, size int) []byte {
	t.Helper()
	m := dnsmessage.Message{Header: dnsmessage.Header{Response: true}, Questions: []dnsmessage.Question{q},
		Answers: addressRecords(q.Name.String(), q.Type, "192.0.2.10", "2001:db8::10")}
	msg, err := m.Pack()
	require.NoError(t, err)
	return append(msg, make([]byte, size-len(msg))...)
}

// sized는 질의마다 size바이트의 응답으로 답하는 서버다.
func sized(t *testing.T, contentType string, size int) *dohServer {
	t.Helper()
	return serveHTTP(t, func(w http.ResponseWriter, _ dnsmessage.Header, q dnsmessage.Question) {
		w.Header().Set("Content-Type", contentType)
		_, _ = w.Write(padded(t, q, size))
	})
}

func TestLookupFailedResponse(t *testing.T) {
	t.Run("200이 아닌 응답은 실패다", func(t *testing.T) {
		_, err := lookup(t, raw(t, http.StatusInternalServerError, doh.MediaType, nil).Server)
		requireFailed(t, err)
	})
	t.Run("Content-Type이 application/dns-message가 아니면 실패다", func(t *testing.T) {
		_, err := lookup(t, sized(t, "application/octet-stream", 100).Server)
		requireFailed(t, err)
	})
	t.Run("DNS 메시지로 읽을 수 없는 본문은 실패다", func(t *testing.T) {
		_, err := lookup(t, raw(t, http.StatusOK, doh.MediaType, []byte("not a dns message")).Server)
		requireFailed(t, err)
	})
	t.Run("본문이 상한 크기면 받고 상한보다 1바이트 크면 실패다", func(t *testing.T) {
		_, err := lookup(t, sized(t, doh.MediaType, doh.MaxResponseBytes).Server)
		require.NoError(t, err)
		_, err = lookup(t, sized(t, doh.MediaType, doh.MaxResponseBytes+1).Server)
		requireFailed(t, err)
	})
	t.Run("리다이렉트는 따라가지 않고 실패다", func(t *testing.T) {
		target := serveDNS(t, addresses("192.0.2.10"))
		s := serveHTTP(t, func(w http.ResponseWriter, _ dnsmessage.Header, _ dnsmessage.Question) {
			w.Header().Set("Location", target.URL+"/dns-query")
			w.WriteHeader(http.StatusTemporaryRedirect)
		})
		_, err := lookup(t, s.Server)
		requireFailed(t, err)
		requests, _, _ := target.seen()
		assert.Empty(t, requests)
	})
	t.Run("정한 시간 안에 답하지 않으면 그 시간에 실패다", func(t *testing.T) {
		release := make(chan struct{})
		s := serveHTTP(t, func(http.ResponseWriter, dnsmessage.Header, dnsmessage.Question) { <-release })
		defer close(release)
		start := time.Now()
		_, err := lookup(t, s.Server)
		requireFailed(t, err)
		assert.Less(t, time.Since(start), 2*time.Second)
	})
}

func TestLookupEnvironmentAndShape(t *testing.T) {
	t.Run("HTTPS_PROXY가 있어도 그 프록시를 거치지 않고 정한 주소로만 묻는다", func(t *testing.T) {
		var proxied atomic.Int32
		proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			proxied.Add(1)
			w.WriteHeader(http.StatusBadGateway)
		}))
		t.Cleanup(proxy.Close)
		for _, name := range []string{"HTTPS_PROXY", "https_proxy", "ALL_PROXY"} {
			t.Setenv(name, proxy.URL)
		}
		t.Setenv("NO_PROXY", "")
		_, err := lookup(t, serveDNS(t, addresses("192.0.2.10")).Server)
		require.NoError(t, err)
		assert.Zero(t, proxied.Load())
	})
	for _, endpoint := range []string{
		"http://dns.example.net/dns-query", "https://user@dns.example.net/dns-query", "https://dns.example.net/dns-query#x",
		"https://dns.example.net/dns-query#", "https:///dns-query", "dns.example.net/dns-query", "",
	} {
		t.Run(endpoint+"는 DNS over HTTPS 주소로 쓰지 않고 묻지도 않는다", func(t *testing.T) {
			require.Error(t, doh.CheckURL(endpoint))
			_, err := doh.New(endpoint, nil, nil, time.Second).LookupNetIP(t.Context(), host)
			requireFailed(t, err)
		})
	}
	t.Run("경로와 쿼리가 있는 https 주소는 쓴다", func(t *testing.T) {
		assert.NoError(t, doh.CheckURL("https://dns.example.net:8443/dns-query?x=1"))
	})
}
