package envoyconfig

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"unicode"

	"github.com/onprem-hipster-timer/auth/internal/config/envvar"
)

// clientIDPattern은 훅 클라이언트 id가 쓸 수 있는 글자다. hook-client 컨테이너가 셸 인수와 Hydra 관리 API의 경로에 그대로 쓴다.
var clientIDPattern = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

// kratosHook은 훅 변수를 읽는다. KRATOS_HOOK_URL이 비어 있으면 nil이다. 주소는 끝의 /를 뗀다. 지원하지 않는 변수(envvar.Removed)에
// 값이 있으면 오류를 반환한다.
func kratosHook() (*KratosHook, error) {
	if err := envvar.CheckRemoved(); err != nil {
		return nil, err
	}
	raw := strings.TrimSpace(envvar.KratosHookURL.Value())
	audience := strings.TrimSpace(envvar.KratosHookAudience.Value())
	switch {
	case raw == "" && audience == "":
		return nil, nil
	case raw == "" || audience == "":
		return nil, fmt.Errorf("%s와 %s는 함께 설정해야 함", envvar.KratosHookURL.Name, envvar.KratosHookAudience.Name)
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != schemeHTTP && u.Scheme != schemeHTTPS || u.Hostname() == "" || u.User != nil ||
		u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return nil, errors.New(envvar.KratosHookURL.Name + "가 사용자 정보, 쿼리 문자열이 없는 http, https 주소가 아님")
	}
	if strings.ContainsFunc(audience, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) {
		return nil, errors.New(envvar.KratosHookAudience.Name + "에 공백이 있음")
	}
	clientID := strings.TrimSpace(envvar.KratosHookClientID.Value())
	if !clientIDPattern.MatchString(clientID) {
		return nil, errors.New(envvar.KratosHookClientID.Name + "에 영문자, 숫자, ., _, -가 아닌 글자가 있음")
	}
	return &KratosHook{URL: strings.TrimSuffix(raw, "/"), Audience: audience, ClientID: clientID}, nil
}
