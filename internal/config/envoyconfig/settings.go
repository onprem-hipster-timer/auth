package envoyconfig

import (
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"

	"golang.org/x/net/http/httpguts"

	"github.com/onprem-hipster-timer/auth/internal/config/envvar"
	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// FromEnv는 Envoy 설정 환경 변수(envvar.Config)를 읽어 Settings를 반환한다. 값을 사용할 수 없으면 이유를 한 줄로 적은 오류를
// 반환한다. 오류에는 헤더 값을 넣지 않는다.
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
	origins, err := corsOrigins(envvar.CORSAllowedOrigins.Value())
	if err != nil {
		return Settings{}, fmt.Errorf("%s를 읽을 수 없음: %w", envvar.CORSAllowedOrigins.Name, err)
	}
	s.CORSOrigins = origins
	if s.ForwardHeaders, err = parseForwardHeaders(envvar.KratosForwardHeaders.Value()); err != nil {
		return Settings{}, fmt.Errorf("%s를 읽을 수 없음: %w", envvar.KratosForwardHeaders.Name, err)
	}
	s.AdminListener = strings.TrimSpace(envvar.AdminListen.Value()) != ""
	s.AdminJWT, err = adminJWT()
	if err != nil {
		return Settings{}, err
	}
	return s, nil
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
		return nil, fmt.Errorf("%s가 http, https 주소가 아님: %q", envvar.AdminJWTJWKSURI.Name, j.JWKSURI)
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
	for _, item := range strings.Split(value, ",") {
		origin := strings.TrimSpace(item)
		u, err := url.Parse(origin)
		if origin == "" || err != nil || u.Scheme != schemeHTTP && u.Scheme != schemeHTTPS || u.Host == "" ||
			u.Scheme+"://"+u.Host != origin || strings.ToLower(origin) != origin {
			return nil, fmt.Errorf("출처 형식이 아님: %q", item)
		}
		origins = append(origins, origin)
	}
	return origins, nil
}

// parseForwardHeaders는 쉼표로 나눈 헤더 이름 목록을 읽어 소문자 이름의 집합을 반환한다. 비어 있으면 빈 집합이다.
// layout.ClientAddressHeaders에 없는 이름이나 빈 항목은 오류다.
func parseForwardHeaders(value string) (map[string]bool, error) {
	names := map[string]bool{}
	if strings.TrimSpace(value) == "" {
		return names, nil
	}
	for _, item := range strings.Split(value, ",") {
		name := strings.ToLower(strings.TrimSpace(item))
		switch {
		case name == "":
			return nil, errors.New("빈 항목이 있음")
		case !slices.Contains(layout.ClientAddressHeaders, name):
			return nil, fmt.Errorf("클라이언트 주소 헤더가 아님: %q", item)
		}
		names[name] = true
	}
	return names, nil
}
