package main

import (
	"encoding/json"
	"errors"
	"flag"
	"os"
	"strings"

	"github.com/onprem-hipster-timer/auth/internal/config/envvar"
	"github.com/onprem-hipster-timer/auth/internal/config/hydraconfig"
	"github.com/onprem-hipster-timer/auth/internal/config/kratosconfig"
	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// Kratos, Hydra 환경 파일은 deploy/compose.yaml의 kratos, hydra 서비스가 environment로 넣는 값을 Kratos, Hydra 설정 키로 담는다.
// policy config에 --kratos-environment, --hydra-environment로 경로를 줄 때만 쓴다. deploy/kubernetes는 두 파일을 서비스마다 따로 둔
// 볼륨에 쓰게 하고, 그 볼륨을 연결한 Kratos, Hydra 컨테이너가 -c로 읽는다. Compose는 이 파일을 쓰지 않는다.

// environmentPerm은 환경 파일의 권한이다. 소유자와 그룹만 읽는다(deploy/kubernetes는 Pod의 fsGroup으로 Kratos에 그룹 권한을 준다).
const environmentPerm = 0o640

// configArgs는 policy config의 인수에서 환경 파일을 쓸 경로를 읽는다. 경로를 주지 않은 파일은 쓰지 않는다. 훅 클라이언트 파일은
// 언제나 layout.HookClientDir에 쓴다.
func configArgs(args []string) (environmentPaths, error) {
	out := environmentPaths{hookClient: layout.HookClientDir}
	fs := flag.NewFlagSet("config", flag.ContinueOnError)
	fs.StringVar(&out.kratos, "kratos-environment", "", "Kratos 환경 파일을 쓸 경로")
	fs.StringVar(&out.hydra, "hydra-environment", "", "Hydra 환경 파일을 쓸 경로")
	if err := fs.Parse(args); err != nil {
		return environmentPaths{}, err
	}
	if fs.NArg() > 0 {
		return environmentPaths{}, errors.New("config가 받지 않는 인수: " + strings.Join(fs.Args(), " "))
	}
	return out, nil
}

// previousHookClient는 지금 있는 훅 클라이언트 파일(layout.HookClientFile)의 내용이다. 없거나 읽을 수 없으면 nil이다.
func (p environmentPaths) previousHookClient() []byte {
	data, _ := os.ReadFile(p.hookClientFile(layout.HookClientFile)) //nolint:gosec // config가 정한 디렉터리의 고정된 파일 이름이다
	return data
}

// composeEnvironment는 deploy/compose.yaml의 kratos, hydra 서비스가 environment로 넣는 값(변수 이름 → 값)을 같은 기본값과
// 같은 조합으로 만든다. 필수 값은 checkServiceEnv가 먼저 확인한다.
func composeEnvironment() (kratos, hydra map[string]string) {
	public := envvar.AuthPublicURL.Value()
	kratos = map[string]string{
		"DSN":                                    dsn(kratosDatabase, kratosDatabaseUser, kratosDatabasePassword),
		"SERVE_PUBLIC_BASE_URL":                  public + layout.IdentityPrefix,
		"SELFSERVICE_DEFAULT_BROWSER_RETURN_URL": public + "/",
		"SECRETS_DEFAULT":                        kratosSecretsDefault.Value(),
		"SECRETS_COOKIE":                         kratosSecretsCookie.Value(),
		"SECRETS_CIPHER":                         kratosSecretsCipher.Value(),
		"COURIER_SMTP_CONNECTION_URI":            serviceSMTPURI.Value(),
	}
	for _, v := range kratosUIURLs {
		flow := strings.TrimSuffix(strings.TrimPrefix(v.Name, "KRATOS_"), "_UI_URL")
		kratos["SELFSERVICE_FLOWS_"+flow+"_UI_URL"] = uiURL(v)
	}
	hydra = map[string]string{
		"DSN":                       dsn(hydraDatabase, hydraDatabaseUser, hydraDatabasePassword),
		"URLS_SELF_ISSUER":          public + "/",
		"SECRETS_SYSTEM":            hydraSecretsSystem.Value(),
		"URLS_LOGIN":                uiURL(kratosUIURLs[0]),
		"URLS_CONSENT":              public + layout.ConsentPath,
		"URLS_LOGOUT":               public + layout.LogoutPath,
		"URLS_POST_LOGOUT_REDIRECT": public + "/",
		"TTL_ACCESS_TOKEN":          accessTokenTTL.Value(),
		"TTL_ID_TOKEN":              accessTokenTTL.Value(),
		"TTL_REFRESH_TOKEN":         refreshTokenTTL.Value(),
	}
	return kratos, hydra
}

// uiURL은 화면 주소 v의 값이다. 비어 있으면 AUTH_PUBLIC_URL/이다.
func uiURL(v envvar.Var) string {
	if value := v.Value(); value != "" {
		return value
	}
	return envvar.AuthPublicURL.Value() + "/"
}

// dsn은 DATABASE_URL/데이터베이스 이름?DATABASE_OPTIONS다. 서비스별 계정이 있으면 user=사용자&password=비밀번호를 쿼리 문자열 끝에 붙인다.
func dsn(database, user, password envvar.Var) string {
	options := databaseOptions.Value()
	out := databaseURL.Value() + "/" + database.Value() + "?" + options
	if u := user.Value(); u != "" {
		if options != "" {
			out += "&"
		}
		out += "user=" + u + "&password=" + password.Value()
	}
	return out
}

// renderEnvironments는 composeEnvironment의 값을 Kratos, Hydra 설정 키(EnvironmentKeys)에 둔 환경 파일(JSON)이다.
func renderEnvironments() (kratos, hydra []byte, err error) {
	kratosValues, hydraValues := composeEnvironment()
	if kratos, err = renderEnvironment(kratosValues, kratosconfig.EnvironmentKeys); err != nil {
		return nil, nil, err
	}
	if hydra, err = renderEnvironment(hydraValues, hydraconfig.EnvironmentKeys); err != nil {
		return nil, nil, err
	}
	return kratos, hydra, nil
}

// renderEnvironment는 values(변수 이름 → 값)를 keys의 설정 키에 둔 JSON이다. 비밀 값 설정(secrets.*)은 목록이므로 값 하나짜리
// 목록으로 둔다.
func renderEnvironment(values, keys map[string]string) ([]byte, error) {
	config := map[string]any{}
	for name, value := range values {
		key, ok := keys[name]
		if !ok {
			return nil, errors.New(name + "의 설정 키가 없음")
		}
		var v any = value
		if strings.HasPrefix(key, "secrets.") {
			v = []string{value}
		}
		setPath(config, strings.Split(key, "."), v)
	}
	out, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(out, '\n'), nil
}

// setPath는 config의 path 자리에 value를 둔다. 중간 객체가 없으면 만든다.
func setPath(config map[string]any, path []string, value any) {
	node := config
	for _, part := range path[:len(path)-1] {
		next, ok := node[part].(map[string]any)
		if !ok {
			next = map[string]any{}
			node[part] = next
		}
		node = next
	}
	node[path[len(path)-1]] = value
}
