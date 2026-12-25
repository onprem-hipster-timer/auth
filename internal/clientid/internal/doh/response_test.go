package doh_test

import (
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/net/dns/dnsmessage"

	"github.com/onprem-hipster-timer/auth/internal/clientid/internal/doh"
	"github.com/onprem-hipster-timer/auth/internal/config/layout"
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

func TestLookupFailedResponse(t *testing.T) {
	for _, status := range []int{
		http.StatusTemporaryRedirect, http.StatusInternalServerError, http.StatusServiceUnavailable, http.StatusGatewayTimeout,
	} {
		t.Run("Envoy 리스너가 "+strconv.Itoa(status)+"로 답하면 실패다", func(t *testing.T) {
			_, err := lookup(t, raw(t, status, doh.MediaType, nil).Server)
			requireFailed(t, err)
		})
	}
	t.Run("Content-Type이 application/dns-message가 아니면 실패다", func(t *testing.T) {
		s := serveHTTP(t, func(w http.ResponseWriter, _ dnsmessage.Header, q dnsmessage.Question) {
			msg, err := (&dnsmessage.Message{Header: dnsmessage.Header{Response: true}, Questions: []dnsmessage.Question{q},
				Answers: addressRecords(q.Name.String(), q.Type, "192.0.2.10", "2001:db8::10")}).Pack()
			assert.NoError(t, err)
			w.Header().Set("Content-Type", "application/octet-stream")
			_, _ = w.Write(msg)
		})
		_, err := lookup(t, s.Server)
		requireFailed(t, err)
	})
	t.Run("DNS 메시지로 읽을 수 없는 본문은 실패다", func(t *testing.T) {
		_, err := lookup(t, raw(t, http.StatusOK, doh.MediaType, []byte("not a dns message")).Server)
		requireFailed(t, err)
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

func TestEndpoint(t *testing.T) {
	for _, endpoint := range []string{
		"http://dns.example.net/dns-query", "https://user@dns.example.net/dns-query", "https://dns.example.net/dns-query#x",
		"https://dns.example.net/dns-query#", "https:///dns-query", "dns.example.net/dns-query", "",
	} {
		t.Run(endpoint+"는 DNS over HTTPS 주소로 쓰지 않는다", func(t *testing.T) {
			require.Error(t, doh.CheckURL(endpoint))
		})
	}
	t.Run("Envoy 리스너의 주소는 루프백의 8084 포트에 받은 경로를 붙인 것이다", func(t *testing.T) {
		assert.Equal(t, "http://127.0.0.1:8084/resolver", doh.Listener(layout.DoHResolverPath))
	})
	t.Run("경로와 쿼리가 있는 https 주소는 쓴다", func(t *testing.T) {
		assert.NoError(t, doh.CheckURL("https://dns.example.net:8443/dns-query?x=1"))
	})
}
