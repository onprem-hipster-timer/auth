package cache

import (
	"errors"
	"net/url"
	"sync"
	"time"

	"golang.org/x/net/publicsuffix"
)

// ErrLimit는 1분 동안 가져오는 문서 수의 상한에 닿았다는 뜻이다.
var ErrLimit = errors.New("1분 동안 가져오는 문서 수의 상한에 닿음")

// ErrNoDomain은 호스트의 등록 가능 도메인을 정할 수 없다는 뜻이다(호스트가 공개 접미사 자체).
var ErrNoDomain = errors.New("호스트의 등록 가능 도메인을 정할 수 없음")

// Limit은 Client ID Metadata Document를 새로 가져오는 수를 센다. 등록 가능 도메인(publicsuffix.EffectiveTLDPlusOne)마다
// 1분에 perDomain개, 모두 합쳐 1분에 total개까지이고, 둘 다 1분마다 고르게 다시 채운다(Budget). 도메인은 maxDomains개까지 센다.
type Limit struct {
	mu         sync.Mutex
	total      *Budget
	domains    map[string]*Budget
	perDomain  int
	maxDomains int
	now        func() time.Time
}

// NewLimit은 1분에 모두 합쳐 total개, 도메인마다 perDomain개까지 받고 도메인을 maxDomains개까지 세는 Limit이다. now는 현재 시각이다.
func NewLimit(total, perDomain, maxDomains int, now func() time.Time) *Limit {
	return &Limit{
		total: PerMinute(total, now), domains: map[string]*Budget{},
		perDomain: perDomain, maxDomains: maxDomains, now: now,
	}
}

// Take는 clientID(urlshape.Check를 통과한 주소)의 문서를 하나 새로 가져와도 되면 도메인과 전체에서 하나씩 쓰고 nil이다.
// 호스트의 등록 가능 도메인을 정할 수 없으면 아무것도 쓰지 않고 ErrNoDomain을 담은 오류다. 도메인의 상한에 닿았으면 전체에서
// 쓰지 않고, 전체의 상한에 닿았으면 그대로 ErrLimit을 담은 오류다.
func (l *Limit) Take(clientID string) error { return l.take(clientID, true) }

// TakeDomain은 Take와 같되 전체에서는 쓰지 않고 전체의 상한도 보지 않는다.
func (l *Limit) TakeDomain(clientID string) error { return l.take(clientID, false) }

func (l *Limit) take(clientID string, total bool) error {
	u, err := url.Parse(clientID)
	if err != nil {
		return errors.Join(ErrNoDomain, err)
	}
	domain, err := publicsuffix.EffectiveTLDPlusOne(u.Host)
	if err != nil {
		return errors.Join(ErrNoDomain, err)
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.domain(domain).Take() {
		return errors.Join(ErrLimit, errors.New("도메인의 상한: "+domain))
	}
	if total && !l.total.Take() {
		return ErrLimit
	}
	return nil
}

// domain은 domain의 Budget이다. 없으면 새로 둔다. 둔 도메인이 maxDomains개이면 1분 넘게 쓰지 않은 도메인(다시 가득 찬
// 도메인)을 모두 버리고, 그래도 가득 차 있으면 가장 오래전에 쓴 도메인 하나를 버린다. 버린 도메인은 다음에 가득 찬 채로
// 다시 센다. 전체 상한은 그대로 적용된다.
func (l *Limit) domain(domain string) *Budget {
	if b, ok := l.domains[domain]; ok {
		return b
	}
	if len(l.domains) >= l.maxDomains {
		now := l.now()
		var oldest string
		for d, b := range l.domains {
			if now.Sub(b.Last()) >= time.Minute {
				delete(l.domains, d)
			} else if oldest == "" || b.Last().Before(l.domains[oldest].Last()) {
				oldest = d
			}
		}
		if len(l.domains) >= l.maxDomains {
			delete(l.domains, oldest)
		}
	}
	b := PerMinute(l.perDomain, l.now)
	l.domains[domain] = b
	return b
}
