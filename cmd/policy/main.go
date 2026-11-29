// policy는 Envoy가 ext_proc로 묻는 gRPC 서버다. layout.PolicyHost:PolicyPort에서 받는다. 같은 주소에서 표준 gRPC 상태 확인
// (grpc.health.v1)에도 응답한다.
//
// 읽는 환경 변수는 policy.EnvVars다.
//
// 설정 제출의 세션은 같은 인스턴스의 Kratos 공개 API(layout.KratosHost:KratosPort)의 /sessions/whoami로 찾는다.
package main

import (
	"context"
	"log"
	"net"
	"strconv"

	"github.com/onprem-hipster-timer/auth/internal/layout"
	"github.com/onprem-hipster-timer/auth/internal/policy"
)

func main() {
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
