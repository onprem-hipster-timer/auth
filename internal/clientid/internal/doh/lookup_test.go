package doh_test

import (
	"net/http"
	"net/netip"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/net/dns/dnsmessage"

	"github.com/onprem-hipster-timer/auth/internal/clientid/internal/doh"
	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

func TestLookupRequest(t *testing.T) {
	t.Run("이름 하나를 A와 AAAA로 한 번씩 POST로 묻고 A 주소, AAAA 주소 순서로 돌려준다", func(t *testing.T) {
		s := serveDNS(t, addresses("192.0.2.10", "2001:db8::10"))
		addrs, err := lookup(t, s.Server)
		require.NoError(t, err)
		assert.Equal(t, []netip.Addr{netip.MustParseAddr("192.0.2.10"), netip.MustParseAddr("2001:db8::10")}, addrs)
		requests, bodies, queries := s.seen()
		require.Len(t, requests, 2)
		for i, r := range requests {
			assert.Equal(t, http.MethodPost, r.Method)
			assert.Equal(t, layout.DoHResolverPath, r.URL.RequestURI())
			assert.Equal(t, doh.MediaType, r.Header.Get("Content-Type"))
			assert.Equal(t, doh.MediaType, r.Header.Get("Accept"))
			var p dnsmessage.Parser
			h, err := p.Start(bodies[i])
			require.NoError(t, err)
			assert.Zero(t, h.ID)
			assert.True(t, h.RecursionDesired)
			all, err := p.AllQuestions()
			require.NoError(t, err)
			assert.Len(t, all, 1)
		}
		var types []dnsmessage.Type
		for _, q := range queries {
			assert.Equal(t, host+".", q.Name.String())
			assert.Equal(t, dnsmessage.ClassINET, q.Class)
			types = append(types, q.Type)
		}
		assert.ElementsMatch(t, []dnsmessage.Type{dnsmessage.TypeA, dnsmessage.TypeAAAA}, types)
	})
	t.Run("0.0.0.0과 ::로 답하면 그 주소를 그대로 돌려준다", func(t *testing.T) {
		addrs, err := lookup(t, serveDNS(t, addresses("0.0.0.0", "::")).Server)
		require.NoError(t, err)
		assert.Equal(t, []netip.Addr{netip.IPv4Unspecified(), netip.IPv6Unspecified()}, addrs)
	})
	t.Run("응답의 질문이 대문자로 바뀌어 있어도 같은 이름으로 받는다", func(t *testing.T) {
		upper := dnsmessage.MustNewName("CLIENT.EXAMPLE.COM.")
		s := serveDNS(t, func(q dnsmessage.Question, m *dnsmessage.Message) {
			m.Questions[0].Name = upper
			m.Answers = addressRecords(upper.String(), q.Type, "192.0.2.10")
		})
		addrs, err := lookup(t, s.Server)
		require.NoError(t, err)
		assert.Equal(t, []netip.Addr{netip.MustParseAddr("192.0.2.10")}, addrs)
	})
}

func TestLookupNoAddress(t *testing.T) {
	for name, r := range map[string]reply{
		"NXDOMAIN으로 답하면":      func(_ dnsmessage.Question, m *dnsmessage.Message) { m.RCode = dnsmessage.RCodeNameError },
		"레코드 없이 NOERROR로 답하면": func(dnsmessage.Question, *dnsmessage.Message) {},
		"다른 이름의 주소만 답하면": func(q dnsmessage.Question, m *dnsmessage.Message) {
			m.Answers = addressRecords("other.example.com.", q.Type, "192.0.2.10", "2001:db8::10")
		},
		"A 질의에 AAAA 레코드로, AAAA 질의에 A 레코드로 답하면": func(q dnsmessage.Question, m *dnsmessage.Message) {
			other := map[dnsmessage.Type]dnsmessage.Type{dnsmessage.TypeA: dnsmessage.TypeAAAA, dnsmessage.TypeAAAA: dnsmessage.TypeA}
			m.Answers = addressRecords(q.Name.String(), other[q.Type], "192.0.2.10", "2001:db8::10")
		},
	} {
		t.Run(name+" 주소가 없다는 답이다", func(t *testing.T) {
			_, err := lookup(t, serveDNS(t, r).Server)
			assert.ErrorIs(t, err, doh.ErrNoAddress)
		})
	}
}

func TestLookupCNAME(t *testing.T) {
	chain := func(last string, addrs ...string) reply {
		return func(q dnsmessage.Question, m *dnsmessage.Message) {
			m.Answers = append(addressRecords(last, q.Type, addrs...),
				record("b.example.net.", &dnsmessage.CNAMEResource{CNAME: dnsmessage.MustNewName(last)}),
				record(host+".", &dnsmessage.CNAMEResource{CNAME: dnsmessage.MustNewName("b.example.net.")}))
		}
	}
	t.Run("같은 응답 안의 CNAME을 순서와 상관없이 따라가 마지막 이름의 주소를 쓰고 대상을 다시 묻지 않는다", func(t *testing.T) {
		s := serveDNS(t, chain("c.example.net.", "192.0.2.20"))
		addrs, err := lookup(t, s.Server)
		require.NoError(t, err)
		assert.Equal(t, []netip.Addr{netip.MustParseAddr("192.0.2.20")}, addrs)
		requests, _, _ := s.seen()
		assert.Len(t, requests, 2)
	})
	t.Run("CNAME 대상의 주소가 응답에 없으면 대상을 다시 묻지 않고 주소가 없다는 답이다", func(t *testing.T) {
		s := serveDNS(t, chain("c.example.net."))
		_, err := lookup(t, s.Server)
		assert.ErrorIs(t, err, doh.ErrNoAddress)
		requests, _, _ := s.seen()
		assert.Len(t, requests, 2)
	})
	t.Run("CNAME 대상이 아닌 이름의 주소는 쓰지 않는다", func(t *testing.T) {
		s := serveDNS(t, func(q dnsmessage.Question, m *dnsmessage.Message) {
			chain("c.example.net.")(q, m)
			m.Answers = append(m.Answers, addressRecords("d.example.net.", q.Type, "192.0.2.30")...)
		})
		_, err := lookup(t, s.Server)
		assert.ErrorIs(t, err, doh.ErrNoAddress)
	})
	t.Run("CNAME이 돌고 돌면 주소가 없다는 답이 아닌 실패다", func(t *testing.T) {
		s := serveDNS(t, func(_ dnsmessage.Question, m *dnsmessage.Message) {
			m.Answers = []dnsmessage.Resource{
				record(host+".", &dnsmessage.CNAMEResource{CNAME: dnsmessage.MustNewName("b.example.net.")}),
				record("b.example.net.", &dnsmessage.CNAMEResource{CNAME: dnsmessage.MustNewName(host + ".")}),
			}
		})
		_, err := lookup(t, s.Server)
		requireFailed(t, err)
	})
}
