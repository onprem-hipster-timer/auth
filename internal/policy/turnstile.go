package policy

import (
	"context"
	"crypto/sha256"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Turnstile siteverify 호출의 시간 상한과 받은 토큰 기록의 상한.
const (
	TurnstileConnectTimeout = 3 * time.Second
	TurnstileTimeout        = 5 * time.Second
	// SpentTokenTTL 은 토큰 유효 시간(300초)에 시계 차이 여유를 더한 기록 유지 시간이다.
	SpentTokenTTL = 330 * time.Second
	// SpentTokenMax 는 기록 수 상한이다. 넘치면 가장 오래된 기록부터 지운다.
	SpentTokenMax = 50_000
)

// Cloudflare 테스트용 비밀 키(항상 통과, 항상 실패, 이미 쓴 토큰). 테스트 키의 위젯은 늘 같은 더미 토큰을 주므로 받은 토큰을 기록하지 않는다.
var testingSecretKeys = map[string]bool{
	"1x0000000000000000000000000000000AA": true,
	"2x0000000000000000000000000000000AA": true,
	"3x0000000000000000000000000000000AA": true,
}

// errTurnstileUnavailable은 확인 엔드포인트에 닿지 않거나 200이 아니거나 응답을 읽을 수 없다는 뜻이다.
var errTurnstileUnavailable = errors.New("Turnstile 확인을 할 수 없음")

// Turnstile 은 Cloudflare Turnstile siteverify로 토큰을 확인한다. 연결은 3초, 응답은 5초까지 기다린다.
// 리다이렉트는 따라가지 않는다. 클라이언트 IP는 보내지 않는다.
//
// 토큰은 한 번만 받는다. siteverify를 부르기 전에 토큰의 SHA-256을 330초 동안 기록하고, 이미 기록한 토큰이면 부르지 않고
// 거절한다. 확인에 실패하거나 확인할 수 없어도 기록은 지우지 않는다. 기록은 프로세스 메모리에 50,000개까지 둔다.
// 테스트용 비밀 키(testingSecretKeys)로는 기록하지 않는다.
type Turnstile struct {
	url, secret string
	client      *http.Client

	mu    sync.Mutex
	now   func() time.Time
	spent map[[sha256.Size]byte]time.Time // 토큰 해시 → 기록이 끝나는 시각
	order [][sha256.Size]byte             // 기록한 순서(끝나는 순서와 같다)
}

// NewTurnstile 은 verifyURL(TURNSTILE_VERIFY_URL)에 secret(TURNSTILE_SECRET_KEY)으로 묻는 Turnstile이다.
func NewTurnstile(verifyURL, secret string) *Turnstile {
	return &Turnstile{
		url:    verifyURL,
		secret: secret,
		client: &http.Client{
			Transport: &http.Transport{
				DialContext:           (&net.Dialer{Timeout: TurnstileConnectTimeout}).DialContext,
				ResponseHeaderTimeout: TurnstileTimeout,
			},
			Timeout: TurnstileConnectTimeout + TurnstileTimeout,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		now:   time.Now,
		spent: map[[sha256.Size]byte]time.Time{},
	}
}

// claim은 처음 보는 토큰이면 기록하고 true, 이미 기록한 토큰이면 false다.
func (t *Turnstile) claim(token string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	now := t.now()
	for len(t.order) > 0 && !t.spent[t.order[0]].After(now) {
		delete(t.spent, t.order[0])
		t.order = t.order[1:]
	}
	digest := sha256.Sum256([]byte(token))
	if _, ok := t.spent[digest]; ok {
		return false
	}
	if len(t.order) >= SpentTokenMax {
		delete(t.spent, t.order[0])
		t.order = t.order[1:]
	}
	t.spent[digest] = now.Add(SpentTokenTTL)
	t.order = append(t.order, digest)
	return true
}

// verify는 토큰이 통과하면 true다. 통과하지 못했거나 이미 받은 토큰이면 false다.
// siteverify에 닿지 않거나, 200이 아니거나, 본문이 success 키에 bool 값을 둔 JSON 객체가 아니면 errTurnstileUnavailable이다.
func (t *Turnstile) verify(ctx context.Context, token string) (bool, error) {
	if !testingSecretKeys[t.secret] && !t.claim(token) {
		log.Printf("이미 받은 Turnstile 토큰을 거절함")
		return false, nil
	}
	form := url.Values{"secret": {t.secret}, "response": {token}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, t.url, strings.NewReader(form.Encode()))
	if err != nil {
		return false, fmt.Errorf("%w: %v", errTurnstileUnavailable, err)
	}
	req.Header.Set("Content-Type", formMediaType)
	resp, err := t.client.Do(req)
	if err != nil {
		return false, fmt.Errorf("%w: %v", errTurnstileUnavailable, err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return false, fmt.Errorf("%w: %v", errTurnstileUnavailable, err)
	}
	if resp.StatusCode != http.StatusOK {
		return false, fmt.Errorf("%w: siteverify status=%d", errTurnstileUnavailable, resp.StatusCode)
	}
	// 겹친 키는 뒤의 값을 읽는다
	var data any
	if err := json.Unmarshal(body, &data, jsontext.AllowDuplicateNames(true)); err != nil {
		return false, fmt.Errorf("%w: siteverify 응답을 읽을 수 없음", errTurnstileUnavailable)
	}
	top, _ := data.(map[string]any)
	success, isBool := top["success"].(bool)
	if !isBool {
		return false, fmt.Errorf("%w: siteverify 응답을 읽을 수 없음", errTurnstileUnavailable)
	}
	return success, nil
}
