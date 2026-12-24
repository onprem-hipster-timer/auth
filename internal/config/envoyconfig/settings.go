package envoyconfig

import (
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/http/httpguts"

	"github.com/onprem-hipster-timer/auth/internal/config/envvar"
)

// 관리 경로 토큰의 JWKS 주소와 CORS 출처가 받는 스킴.
const (
	schemeHTTP  = "http"
	schemeHTTPS = "https"
)

// FromEnv는 Envoy 설정 환경 변수(envvar.Config)를 읽어 Settings를 반환한다. 값을 사용할 수 없으면 이유를 한 줄로 적은 오류를
// 반환한다. 오류에는 헤더 값을 넣지 않는다. DNS over HTTPS 주소의 모양은 clientconfig.FromEnv가 확인한다.
func FromEnv() (Settings, error) {
	var s Settings
	name := strings.ToLower(strings.TrimSpace(envvar.OriginHeaderName.Value()))
	value := envvar.OriginHeaderValue.Value()
	switch {
	case name == "" && value == "":
	case name == "" || value == "":
		return Settings{}, fmt.Errorf("%s와 %s는 함께 설정해야 함", envvar.OriginHeaderName.Name, envvar.OriginHeaderValue.Name)
	case !httpguts.ValidHeaderFieldName(name):
		return Settings{}, fmt.Errorf("%s가 헤더 이름이 아님: %q", envvar.OriginHeaderName.Name, name)
	case !httpguts.ValidHeaderFieldValue(value) || strings.TrimSpace(value) != value:
		return Settings{}, errors.New(envvar.OriginHeaderValue.Name + "를 헤더 값으로 사용할 수 없음")
	default:
		s.OriginHeader, s.OriginValue = name, value
	}
	hops, err := trustedProxyHops()
	if err != nil {
		return Settings{}, err
	}
	s.TrustedProxyHops = hops
	origins, err := corsOrigins(envvar.CORSAllowedOrigins.Value())
	if err != nil {
		return Settings{}, fmt.Errorf("%s를 읽을 수 없음: %w", envvar.CORSAllowedOrigins.Name, err)
	}
	s.CORSOrigins = origins
	if s.RateLimit, err = rateLimit(); err != nil {
		return Settings{}, err
	}
	s.AdminListener = strings.TrimSpace(envvar.AdminListen.Value()) != ""
	s.AdminJWT, err = adminJWT()
	if err != nil {
		return Settings{}, err
	}
	if s.KratosHook, err = kratosHook(); err != nil {
		return Settings{}, err
	}
	if s.ClientIDMetadata, err = envvar.ClientIDMetadataEnabled.Bool(); err != nil {
		return Settings{}, fmt.Errorf("%s를 읽을 수 없음: %w", envvar.ClientIDMetadataEnabled.Name, err)
	}
	if s.ClientIDMetadata {
		if s.ClientMetadataProxy, err = envvar.ProxyAddress(); err != nil {
			return Settings{}, err
		}
		s.Resolver = envvar.ClientIDMetadataResolver.Value()
		s.NewDomainResolver = envvar.ClientIDMetadataNewDomainResolver.Value()
	}
	if s.ReadyTimeout, err = envvar.ReadyTimeout(); err != nil {
		return Settings{}, err
	}
	return s, nil
}

// maxTrustedProxyHops는 TRUSTED_PROXY_HOPS의 최댓값이다.
const maxTrustedProxyHops = 10

// trustedProxyHops는 TRUSTED_PROXY_HOPS를 읽는다. 비어 있으면 0이다.
func trustedProxyHops() (uint32, error) {
	value := envvar.TrustedProxyHops.Value()
	if value == "" {
		return 0, nil
	}
	hops, err := strconv.ParseUint(value, 10, 32)
	if err != nil || hops > maxTrustedProxyHops {
		return 0, fmt.Errorf("%s가 0부터 %d까지의 정수가 아님", envvar.TrustedProxyHops.Name, maxTrustedProxyHops)
	}
	return uint32(hops), nil
}

// adminJWT는 관리 경로 토큰 변수를 읽는다. 모두 비어 있으면 nil이다.
func adminJWT() (*AdminJWT, error) {
	vars := []envvar.Var{
		envvar.AdminJWTIssuer, envvar.AdminJWTJWKSURI, envvar.AdminJWTAudience, envvar.AdminJWTSubjects,
	}
	var values, names []string
	set := 0
	for _, v := range vars {
		value := strings.TrimSpace(v.Value())
		values, names = append(values, value), append(names, v.Name)
		if value != "" {
			set++
		}
	}
	switch set {
	case 0:
		return nil, nil
	case len(vars):
	default:
		return nil, fmt.Errorf("%s는 모두 설정하거나 모두 비워야 함", strings.Join(names, ", "))
	}
	j := &AdminJWT{Issuer: values[0], JWKSURI: values[1], Audience: values[2]}
	u, err := url.Parse(j.JWKSURI)
	if err != nil || u.Scheme != schemeHTTP && u.Scheme != schemeHTTPS || u.Hostname() == "" || u.User != nil {
		return nil, errors.New(envvar.AdminJWTJWKSURI.Name + "가 http, https 주소가 아님")
	}
	for _, item := range strings.Split(values[3], ",") {
		sub := strings.TrimSpace(item)
		if sub == "" {
			return nil, errors.New(envvar.AdminJWTSubjects.Name + "에 빈 항목이 있음")
		}
		j.Subjects = append(j.Subjects, sub)
	}
	return j, nil
}

// corsOrigins는 쉼표로 구분한 출처 목록을 읽는다. 각 항목은 앞뒤 공백을 제거한 뒤 소문자 "스킴://호스트[:포트]"(스킴은 http,
// https)여야 하며 경로, 쿼리 문자열, 사용자 정보가 없어야 한다. 비어 있으면 nil이다.
func corsOrigins(value string) ([]string, error) {
	if strings.TrimSpace(value) == "" {
		return nil, nil
	}
	var origins []string
	for i, item := range strings.Split(value, ",") {
		origin := strings.TrimSpace(item)
		u, err := url.Parse(origin)
		if origin == "" || err != nil || u.Scheme != schemeHTTP && u.Scheme != schemeHTTPS || u.Host == "" ||
			u.Scheme+"://"+u.Host != origin || strings.ToLower(origin) != origin {
			return nil, fmt.Errorf("%d번째 항목이 출처 형식이 아님", i+1)
		}
		origins = append(origins, origin)
	}
	return origins, nil
}

// DefaultRateLimit은 요청 제한 변수를 설정하지 않았을 때의 RateLimit이다.
var DefaultRateLimit = RateLimit{PerAddress: 60, PerIdentifier: 5, Window: 60 * time.Second}

// maxRateLimitValue는 요청 제한 횟수와 집계 기간(초)의 최댓값이다. Envoy의 토큰 수 상한(uint32)보다 작고, 초로는 약 68년이다.
const maxRateLimitValue = 1 << 31

// rateLimit은 요청 제한 변수를 읽는다. RATE_LIMIT_ENABLED가 거짓이면 nil이다.
func rateLimit() (*RateLimit, error) {
	enabled, err := envvar.RateLimitEnabled.Bool()
	if err != nil {
		return nil, fmt.Errorf("%s를 읽을 수 없음: %w", envvar.RateLimitEnabled.Name, err)
	}
	if !enabled {
		return nil, nil
	}
	var rl RateLimit
	var seconds int
	for _, setting := range []struct {
		v   envvar.Var
		out *int
	}{
		{envvar.RateLimitPerIP, &rl.PerAddress}, {envvar.RateLimitPerIdentifier, &rl.PerIdentifier},
		{envvar.RateLimitWindow, &seconds},
	} {
		if *setting.out, err = setting.v.PositiveInt(); err != nil {
			return nil, fmt.Errorf("요청 제한 설정을 읽을 수 없음: %s: %w", setting.v.Name, err)
		}
		if *setting.out > maxRateLimitValue {
			return nil, fmt.Errorf("요청 제한 설정을 읽을 수 없음: %s: %d보다 큰 값", setting.v.Name, maxRateLimitValue)
		}
	}
	rl.Window = time.Duration(seconds) * time.Second
	return &rl, nil
}
