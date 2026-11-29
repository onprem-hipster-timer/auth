package envoyconfig

import (
	"errors"
	"fmt"
	"net/url"
	"strings"

	"golang.org/x/net/http/httpguts"

	"github.com/onprem-hipster-timer/auth/internal/policy"
)

// FromEnv는 Envoy 설정 환경 변수(policy.EnvVars)를 읽어 Settings를 반환한다. 값을 사용할 수 없으면 이유를 한 줄로 적은 오류를
// 반환한다. 오류에는 헤더 값을 넣지 않는다.
func FromEnv() (Settings, error) {
	var s Settings
	name := strings.ToLower(strings.TrimSpace(policy.OriginHeaderNameEnv.Value()))
	value := policy.OriginHeaderValueEnv.Value()
	switch {
	case name == "" && value == "":
	case name == "" || value == "":
		return Settings{}, fmt.Errorf("%s와 %s는 함께 설정해야 함", policy.OriginHeaderNameEnv.Name, policy.OriginHeaderValueEnv.Name)
	case !httpguts.ValidHeaderFieldName(name):
		return Settings{}, fmt.Errorf("%s가 헤더 이름이 아님: %q", policy.OriginHeaderNameEnv.Name, name)
	case !httpguts.ValidHeaderFieldValue(value) || strings.TrimSpace(value) != value:
		return Settings{}, errors.New(policy.OriginHeaderValueEnv.Name + "를 헤더 값으로 사용할 수 없음")
	default:
		s.OriginHeader, s.OriginValue = name, value
	}
	origins, err := corsOrigins(policy.CORSAllowedOriginsEnv.Value())
	if err != nil {
		return Settings{}, fmt.Errorf("%s를 읽을 수 없음: %w", policy.CORSAllowedOriginsEnv.Name, err)
	}
	s.CORSOrigins = origins
	return s, nil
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
		if origin == "" || err != nil || u.Scheme != "http" && u.Scheme != "https" || u.Host == "" ||
			u.Scheme+"://"+u.Host != origin || strings.ToLower(origin) != origin {
			return nil, fmt.Errorf("출처 형식이 아님: %q", item)
		}
		origins = append(origins, origin)
	}
	return origins, nil
}
