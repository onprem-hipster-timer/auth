// policy는 Envoy가 ext_proc로 묻는 gRPC 서버다. layout.PolicyHost:PolicyPort에서 받는다. 같은 주소에서 표준 gRPC 상태 확인
// (grpc.health.v1)에도 응답한다.
//
// 읽는 환경 변수는 policy.EnvVars다.
//
// 설정 제출의 세션은 같은 인스턴스의 Kratos 공개 API(layout.KratosHost:KratosPort)의 /sessions/whoami로 찾는다.
//
// policy config는 서버를 실행하지 않고 환경 변수로 읽은 Envoy 설정과 Kratos 추가 설정을 configDir/envoy.json,
// configDir/kratos.json에 쓰고 종료한다.
package main

import (
	"context"
	"log"
	"net"
	"os"
	"path/filepath"
	"strconv"

	"github.com/onprem-hipster-timer/auth/internal/envoyconfig"
	"github.com/onprem-hipster-timer/auth/internal/kratosconfig"
	"github.com/onprem-hipster-timer/auth/internal/layout"
	"github.com/onprem-hipster-timer/auth/internal/policy"
)

func main() {
	if len(os.Args) == 2 && os.Args[1] == "config" {
		if err := writeConfig(configDir); err != nil {
			log.Fatal(err)
		}
		return
	}
	var lc net.ListenConfig
	address := net.JoinHostPort(layout.PolicyHost, strconv.Itoa(layout.PolicyPort))
	lis, err := lc.Listen(context.Background(), "tcp", address)
	if err != nil {
		log.Fatal(err)
	}
	var limiter *policy.SubmitLimiter
	if flag(policy.RateLimitEnabledEnv) {
		limits, err := policy.LimitsFromEnv()
		if err != nil {
			log.Fatalf("요청 제한 설정을 읽을 수 없음: %v", err)
		}
		limiter = policy.NewSubmitLimiter(policy.NewMemoryLimitStore(), limits)
	}
	var guest *policy.Guest
	if flag(policy.GuestEnabledEnv) {
		guest = &policy.Guest{
			SchemaID: policy.GuestSchemaIDEnv.Value(),
			Turnstile: policy.NewTurnstile(
				policy.TurnstileVerifyURLEnv.Value(),
				policy.TurnstileSecretKeyEnv.Value(),
			),
		}
		if guest.SchemaID == "" {
			log.Fatalf("%s=true에는 %s를 빈 값으로 둘 수 없음", policy.GuestEnabledEnv.Name, policy.GuestSchemaIDEnv.Name)
		}
		if policy.TurnstileSecretKeyEnv.Value() == "" {
			log.Fatalf("%s=true에는 %s 값이 필요함", policy.GuestEnabledEnv.Name, policy.TurnstileSecretKeyEnv.Name)
		}
	}
	hook, err := policy.NewMailSubmitHook(policy.MailSubmitHookURLEnv.Value(), policy.MailSubmitHookHeaderEnv.Value())
	if err != nil {
		log.Fatalf("%s를 읽을 수 없음: %v", policy.MailSubmitHookHeaderEnv.Name, err)
	}
	clientIPHeader, err := policy.ParseClientIPHeader(policy.ClientIPHeaderEnv.Value())
	if err != nil {
		log.Fatalf("%s를 읽을 수 없음: %v", policy.ClientIPHeaderEnv.Name, err)
	}
	forwardHeaders, err := policy.ParseForwardHeaders(policy.KratosForwardHeadersEnv.Value())
	if err != nil {
		log.Fatalf("%s를 읽을 수 없음: %v", policy.KratosForwardHeadersEnv.Name, err)
	}
	kratosURL := "http://" + net.JoinHostPort(layout.KratosHost, strconv.Itoa(layout.KratosPort))
	server := policy.NewGRPCServer(&policy.Server{
		Courier:        hook,
		Limiter:        limiter,
		Sessions:       policy.NewSessionLookup(kratosURL),
		Guest:          guest,
		ClientIPHeader: clientIPHeader,
		ForwardHeaders: forwardHeaders,
	})
	log.Fatal(server.Serve(lis))
}

// flag는 환경 변수 v를 EnvVar.Bool로 읽는다. 읽을 수 없으면 시작하지 않는다.
func flag(v policy.EnvVar) bool {
	enabled, err := v.Bool()
	if err != nil {
		log.Fatalf("%s를 읽을 수 없음: %v", v.Name, err)
	}
	return enabled
}

// configDir는 policy config가 설정 파일을 쓰는 디렉터리다. deploy/compose.yaml이 Envoy와 공유하는 볼륨을 이 경로에 연결한다.
const configDir = "/config"

// writeConfig는 Envoy 설정을 dir/envoy.json에, Kratos 추가 설정을 dir/kratos.json에 쓴다. 같은 디렉터리의 임시 파일에 쓴 뒤
// 이름을 바꿔, 읽는 쪽이 쓰는 중인 파일을 읽지 않게 한다.
func writeConfig(dir string) error {
	settings, err := envoyconfig.FromEnv()
	if err != nil {
		return err
	}
	hooks, err := kratosconfig.FromEnv()
	if err != nil {
		return err
	}
	token, err := kratosconfig.APITokenFromEnv()
	if err != nil {
		return err
	}
	envoy, err := envoyconfig.Render(settings)
	if err != nil {
		return err
	}
	kratos, err := kratosconfig.Render(hooks, token)
	if err != nil {
		return err
	}
	if err := writeFile(filepath.Join(dir, "envoy.json"), envoy); err != nil {
		return err
	}
	return writeFile(filepath.Join(dir, "kratos.json"), kratos)
}

// writeFile은 data를 path에 0644 권한으로 쓴다. 임시 파일에 쓴 뒤 이름을 바꾼다.
func writeFile(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o644); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
