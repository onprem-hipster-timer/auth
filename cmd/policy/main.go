// policy는 Envoy가 ext_proc로 묻는 gRPC 서버다. layout.PolicyHost:PolicyPort에서 받는다.
//
// 읽는 환경 변수는 policy.EnvVars다.
//
// 설정 제출의 세션은 같은 인스턴스의 Kratos 공개 API(layout.KratosHost:KratosPort)의 /sessions/whoami로 찾는다.
package main

import (
	"log"
	"net"
	"os"
	"strconv"

	extprocv3 "github.com/envoyproxy/go-control-plane/envoy/service/ext_proc/v3"
	"google.golang.org/grpc"

	"github.com/onprem-hipster-timer/auth/internal/layout"
	"github.com/onprem-hipster-timer/auth/internal/policy"
)

func main() {
	lis, err := net.Listen("tcp", net.JoinHostPort(layout.PolicyHost, strconv.Itoa(layout.PolicyPort)))
	if err != nil {
		log.Fatal(err)
	}
	var limiter *policy.SubmitLimiter
	if flag(policy.RateLimitEnabledEnv) {
		limiter = policy.NewSubmitLimiter()
	}
	var guest *policy.Guest
	if flag(policy.GuestEnabledEnv) {
		guest = &policy.Guest{
			SchemaID: setting(policy.GuestSchemaIDEnv),
			Turnstile: policy.NewTurnstile(
				setting(policy.TurnstileVerifyURLEnv),
				os.Getenv(policy.TurnstileSecretKeyEnv.Name),
			),
		}
		if guest.SchemaID == "" {
			log.Fatalf("%s=true에는 %s를 빈 값으로 둘 수 없음", policy.GuestEnabledEnv.Name, policy.GuestSchemaIDEnv.Name)
		}
		if os.Getenv(policy.TurnstileSecretKeyEnv.Name) == "" {
			log.Fatalf("%s=true에는 %s 값이 필요함", policy.GuestEnabledEnv.Name, policy.TurnstileSecretKeyEnv.Name)
		}
	}
	hook, err := policy.NewMailSubmitHook(os.Getenv(policy.MailSubmitHookURLEnv.Name), os.Getenv(policy.MailSubmitHookHeaderEnv.Name))
	if err != nil {
		log.Fatalf("%s를 읽을 수 없음: %v", policy.MailSubmitHookHeaderEnv.Name, err)
	}
	clientIPHeader, err := policy.ParseClientIPHeader(os.Getenv(policy.ClientIPHeaderEnv.Name))
	if err != nil {
		log.Fatalf("%s를 읽을 수 없음: %v", policy.ClientIPHeaderEnv.Name, err)
	}
	forwardHeaders, err := policy.ParseForwardHeaders(os.Getenv(policy.KratosForwardHeadersEnv.Name))
	if err != nil {
		log.Fatalf("%s를 읽을 수 없음: %v", policy.KratosForwardHeadersEnv.Name, err)
	}
	server := grpc.NewServer()
	extprocv3.RegisterExternalProcessorServer(server, &policy.Server{
		Courier:        hook,
		Limiter:        limiter,
		Sessions:       policy.NewSessionLookup("http://" + net.JoinHostPort(layout.KratosHost, strconv.Itoa(layout.KratosPort))),
		Guest:          guest,
		ClientIPHeader: clientIPHeader,
		ForwardHeaders: forwardHeaders,
	})
	log.Fatal(server.Serve(lis))
}

// flag는 환경 변수 v를 strconv.ParseBool로 읽는다. 없거나 비었으면 v.Default다.
func flag(v policy.EnvVar) bool {
	value := os.Getenv(v.Name)
	if value == "" {
		value = v.Default
	}
	enabled, err := strconv.ParseBool(value)
	if err != nil {
		log.Fatalf("%s를 읽을 수 없음: %v", v.Name, err)
	}
	return enabled
}

// setting은 환경 변수 v의 값이다. 없으면 v.Default다(빈 값으로 두면 빈 값이다).
func setting(v policy.EnvVar) string {
	if value, ok := os.LookupEnv(v.Name); ok {
		return value
	}
	return v.Default
}
