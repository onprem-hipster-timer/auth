package consent

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"
	"time"
	"uuid"

	"github.com/onprem-hipster-timer/auth/internal/adapter/outbound"
	"github.com/onprem-hipster-timer/auth/internal/clientid/clientconfig"
	"github.com/onprem-hipster-timer/auth/internal/config/envvar"
	"github.com/onprem-hipster-timer/auth/internal/config/layout"
	"github.com/onprem-hipster-timer/auth/internal/consent/internal/hydra"
	"github.com/onprem-hipster-timer/auth/internal/consent/internal/kratosadmin"
	"github.com/onprem-hipster-timer/auth/internal/ory/whoami"
)

// Hydra, Kratos 호출의 시간 상한.
const (
	// ConnectTimeout은 Hydra, Kratos에 연결하는 시간의 상한이다.
	ConnectTimeout = 3 * time.Second
	// RequestTimeout은 요청 하나를 처리하며 Hydra, Kratos를 호출하는 시간 전부의 상한이다.
	RequestTimeout = 10 * time.Second
)

// UIURLFromEnv는 envvar.ConsentUIURL을 읽는다. 비어 있으면 빈 값이다. http, https 절대 주소가 아니면 이유를 한 줄로 적은
// 오류를 반환한다.
func UIURLFromEnv() (string, error) {
	value := envvar.ConsentUIURL.Value()
	if value == "" {
		return "", nil
	}
	u, err := url.Parse(value)
	if err != nil || u.Scheme != "http" && u.Scheme != "https" || u.Host == "" {
		return "", errors.New(envvar.ConsentUIURL.Name + "가 http, https 주소가 아님")
	}
	return value, nil
}

// SecondFactorExemptFromEnv는 envvar.SecondFactorExemptIdentities의 identity id를 Kratos가 쓰는 소문자 표기로 읽는다. 비어 있으면
// nil이다. UUID가 아닌 항목(빈 항목 포함)이 있으면 이유를 한 줄로 적은 오류를 반환한다.
func SecondFactorExemptFromEnv() ([]string, error) {
	var out []string
	for item := range envvar.SecondFactorExemptIdentities.Items() {
		id, err := uuid.Parse(item)
		if err != nil {
			return nil, fmt.Errorf("%s의 항목 %q가 UUID가 아님", envvar.SecondFactorExemptIdentities.Name, item)
		}
		out = append(out, id.String())
	}
	return out, nil
}

// LocalUpstreams는 같은 네트워크 네임스페이스의 Hydra 관리 API, Kratos 관리 API, Kratos 공개 API(internal/config/layout)다.
func LocalUpstreams() Upstreams {
	address := func(host string, port int) string { return "http://" + net.JoinHostPort(host, strconv.Itoa(port)) }
	return Upstreams{
		HydraAdmin:   address(layout.HydraAdminHost, layout.HydraAdminPort),
		KratosAdmin:  address(layout.KratosAdminHost, layout.KratosAdminPort),
		KratosPublic: address(layout.KratosHost, layout.KratosPort),
	}
}

// New는 uiURL(CONSENT_UI_URL)과 기본 설정(clientconfig.Default)과 upstreams의 Hydra 관리 API(internal/consent/internal/hydra),
// Kratos 관리 API(internal/consent/internal/kratosadmin), Kratos 공개 API(internal/ory/whoami)로 처리하고 계정 접근 기록을 표준
// 출력에 쓰는 Service다.
func New(uiURL string, upstreams Upstreams) *Service {
	client := outbound.NewClient(ConnectTimeout, RequestTimeout)
	requests := hydra.New(upstreams.HydraAdmin, client)
	return &Service{
		UIURL:      uiURL,
		Requests:   requests,
		Logouts:    requests,
		Approved:   requests,
		Identities: kratosadmin.New(upstreams.KratosAdmin, client),
		Sessions:   whoami.New(upstreams.KratosPublic),
		ClientIDs:  clientconfig.Default(),
		Records:    os.Stdout,
	}
}
