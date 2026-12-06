package doh

import (
	"errors"
	"net/netip"
	"strings"

	"golang.org/x/net/dns/dnsmessage"
)

// MaxCNAMEs는 응답 안에서 따라가는 CNAME 수의 상한이다.
const MaxCNAMEs = 8

// build는 host(끝 점 없음)에 점을 붙인 이름의 qtype 질의다. RFC 8484가 권하는 대로 ID는 0이고 재귀 질의를 요청한다.
func build(host string, qtype dnsmessage.Type) (dnsmessage.Question, []byte, error) {
	name, err := dnsmessage.NewName(host + ".")
	if err != nil {
		return dnsmessage.Question{}, nil, err
	}
	q := dnsmessage.Question{Name: name, Type: qtype, Class: dnsmessage.ClassINET}
	b := dnsmessage.NewBuilder(nil, dnsmessage.Header{RecursionDesired: true})
	if err := b.StartQuestions(); err != nil {
		return q, nil, err
	}
	if err := b.Question(q); err != nil {
		return q, nil, err
	}
	msg, err := b.Finish()
	return q, msg, err
}

// parse는 질의 q의 응답 msg에서 주소를 읽는다. ID가 0이 아니거나, 질문이 q 하나가 아니거나, 잘린(TC) 응답이거나, RCODE가
// NOERROR, NXDOMAIN이 아니면 오류다. NXDOMAIN이거나 주소가 없으면 ErrNoAddress다.
//
// 주소는 이름과 타입이 질문과 맞는 레코드에서만 읽는다. 질문의 이름에 CNAME이 있으면 같은 응답 안에서 MaxCNAMEs개까지 따라가
// 마지막 이름의 레코드를 읽고, CNAME 대상을 다시 묻지 않는다.
func parse(msg []byte, q dnsmessage.Question) ([]netip.Addr, error) {
	var p dnsmessage.Parser
	h, err := p.Start(msg)
	if err != nil {
		return nil, err
	}
	switch {
	case !h.Response || h.ID != 0 || h.OpCode != 0:
		return nil, errors.New("질의에 대한 DNS 응답이 아님")
	case h.Truncated:
		return nil, errors.New("잘린 DNS 응답")
	}
	questions, err := p.AllQuestions()
	if err != nil {
		return nil, err
	}
	if len(questions) != 1 || !sameName(questions[0].Name, q.Name.String()) || questions[0].Type != q.Type ||
		questions[0].Class != q.Class {
		return nil, errors.New("DNS 응답의 질문이 질의와 다름")
	}
	switch h.RCode {
	case dnsmessage.RCodeSuccess:
	case dnsmessage.RCodeNameError:
		return nil, ErrNoAddress
	default:
		return nil, errors.New("DNS 응답 코드: " + h.RCode.String())
	}
	answers, err := p.AllAnswers()
	if err != nil {
		return nil, err
	}
	name, err := follow(answers, q.Name.String())
	if err != nil {
		return nil, err
	}
	addrs := addresses(answers, name, q.Type)
	if len(addrs) == 0 {
		return nil, ErrNoAddress
	}
	return addrs, nil
}

// follow는 name에서 시작해 answers의 CNAME을 MaxCNAMEs개까지 따라간 이름이다. 더 따라가야 하면 오류다.
func follow(answers []dnsmessage.Resource, name string) (string, error) {
	for range MaxCNAMEs + 1 {
		next, ok := cname(answers, name)
		if !ok {
			return name, nil
		}
		name = next
	}
	return "", errors.New("DNS 응답의 CNAME이 너무 많음")
}

// cname은 answers에서 name의 CNAME 대상이다.
func cname(answers []dnsmessage.Resource, name string) (string, bool) {
	for _, a := range answers {
		if r, ok := a.Body.(*dnsmessage.CNAMEResource); ok && a.Header.Class == dnsmessage.ClassINET &&
			sameName(a.Header.Name, name) {
			return r.CNAME.String(), true
		}
	}
	return "", false
}

// addresses는 answers 중 이름이 name이고 타입이 qtype인 레코드의 주소다.
func addresses(answers []dnsmessage.Resource, name string, qtype dnsmessage.Type) []netip.Addr {
	var addrs []netip.Addr
	for _, a := range answers {
		if a.Header.Class != dnsmessage.ClassINET || a.Header.Type != qtype || !sameName(a.Header.Name, name) {
			continue
		}
		switch r := a.Body.(type) {
		case *dnsmessage.AResource:
			addrs = append(addrs, netip.AddrFrom4(r.A))
		case *dnsmessage.AAAAResource:
			addrs = append(addrs, netip.AddrFrom16(r.AAAA))
		}
	}
	return addrs
}

// sameName은 DNS 이름 n이 name과 대소문자를 빼고 같은지다.
func sameName(n dnsmessage.Name, name string) bool {
	return strings.EqualFold(n.String(), name)
}
