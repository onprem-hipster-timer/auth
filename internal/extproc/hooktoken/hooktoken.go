// Package hooktoken은 Envoy 훅 리스너가 ext_proc로 묻는 hook-client다(cmd/policy hook-client). 훅 요청마다 요청 헤더만 받아
// Authorization을 훅 클라이언트의 액세스 토큰(Bearer)으로 바꾸고, 토큰을 받지 못하면 요청을 전달하지 않고 401로 응답한다.
//
// 토큰은 훅 요청이 왔을 때만 Hydra에서 받는다. 시작할 때와 훅 요청이 없는 동안에는 Hydra를 호출하지 않는다. 프로세스에서
// 처음 토큰이 필요할 때 훅 클라이언트를 Hydra에 등록하고, 받은 토큰은 만료 layout.HookTokenRenewBefore 전까지 다시 쓴다.
// 클라이언트 비밀 값과 토큰은 기록하지 않는다.
package hooktoken

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/onprem-hipster-timer/auth/internal/adapter/outbound"
	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// Tokens는 훅 클라이언트의 액세스 토큰을 Hydra에서 받아 만료 직전까지 보관한다. 토큰을 기다리는 호출이 여럿이어도 Hydra에는
// 한 번만 요청한다.
type Tokens struct {
	client hookClient
	// body는 훅 클라이언트 파일에 든 클라이언트다. Hydra 관리 API의 클라이언트 생성 본문으로 그대로 보낸다
	body                []byte
	publicURL, adminURL string
	http                *http.Client
	now                 func() time.Time
	// turn은 받아 둔 토큰을 보거나 새로 받는 차례다. 한 호출만 가진다
	turn       chan struct{}
	token      string
	renewAt    time.Time
	registered bool
}

// LocalHydra는 같은 네트워크 네임스페이스의 Hydra(layout.HydraHost:HydraPort, HydraAdminHost:HydraAdminPort)다.
func LocalHydra() Hydra {
	address := func(host string, port int) string {
		return "http://" + net.JoinHostPort(host, strconv.Itoa(port)) // NOSONAR go:S5332 같은 네트워크 네임스페이스의 루프백 주소다.
	}
	return Hydra{
		Public: address(layout.HydraHost, layout.HydraPort),
		Admin:  address(layout.HydraAdminHost, layout.HydraAdminPort),
	}
}

// New는 file(layout.HookClientFile의 내용, 클라이언트 하나를 담은 JSON 목록)의 클라이언트를 hydra의 관리 API에 등록하고 hydra의
// 공개 API의 토큰 엔드포인트에서 토큰을 받는 Tokens다. 만들 때는 Hydra를 호출하지 않는다. 클라이언트가 하나가 아니거나
// client_id, client_secret, audience 하나가 없으면 err다.
func New(file []byte, hydra Hydra) (*Tokens, error) {
	var clients []jsontext.Value
	if err := json.Unmarshal(file, &clients); err != nil || len(clients) != 1 {
		return nil, errors.New("훅 클라이언트 파일이 클라이언트 하나를 담은 JSON 목록이 아님")
	}
	var c hookClient
	if err := json.Unmarshal(clients[0], &c); err != nil || c.ID == "" || c.Secret == "" || len(c.Audience) != 1 {
		return nil, errors.New("훅 클라이언트에 client_id, client_secret, audience 하나가 없음")
	}
	return &Tokens{
		client: c, body: clients[0], publicURL: hydra.Public, adminURL: hydra.Admin,
		http: &http.Client{CheckRedirect: outbound.NoRedirect}, now: time.Now, turn: make(chan struct{}, 1),
	}, nil
}

// Token은 훅 요청에 넣을 액세스 토큰이다. 받아 둔 토큰의 만료까지 layout.HookTokenRenewBefore(유효 시간의 절반보다 길면 절반)보다
// 많이 남았으면 그 토큰이고, 아니면 Hydra에서 새로 받는다. 받지 못하면 err이고 다음 호출이 다시 받는다. 앞선 호출이 토큰을 받는
// 동안에는 그 결과를 기다리고, 기다리는 동안 ctx가 끝나면 ctx의 오류를 반환한다.
func (t *Tokens) Token(ctx context.Context) (string, error) {
	select {
	case t.turn <- struct{}{}:
	case <-ctx.Done():
		return "", ctx.Err()
	}
	defer func() { <-t.turn }()
	if t.token != "" && t.now().Before(t.renewAt) {
		return t.token, nil
	}
	start := t.now()
	token, lifetime, err := t.fetch(ctx)
	if err != nil {
		return "", err
	}
	t.token, t.renewAt = token, start.Add(lifetime-min(layout.HookTokenRenewBefore, lifetime/2))
	return token, nil
}

// fetch는 Hydra에서 토큰과 그 유효 시간을 받는다. 이 프로세스에서 처음이면 먼저 훅 클라이언트를 등록한다. 등록해 둔 클라이언트를
// Hydra가 인증하지 못하면(Hydra의 데이터가 바뀌었다) 한 번 다시 등록하고 다시 받는다.
func (t *Tokens) fetch(ctx context.Context) (string, time.Duration, error) {
	registeredBefore := t.registered
	if !t.registered {
		if err := t.register(ctx); err != nil {
			return "", 0, err
		}
		t.registered = true
	}
	token, lifetime, err := t.request(ctx)
	if errors.Is(err, errInvalidClient) && registeredBefore {
		if err := t.register(ctx); err != nil {
			return "", 0, err
		}
		token, lifetime, err = t.request(ctx)
	}
	return token, lifetime, err
}
