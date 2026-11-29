// policy는 Envoy가 ext_proc로 묻는 gRPC 서버다. 127.0.0.1:9000에서 받는다.
//
// KRATOS_COURIER_JOB(예: projects/<project>/locations/<region>/jobs/kratos-courier)이 있으면 메일 제출이 성공할 때
// 그 Cloud Run 잡의 실행을 요청한다. 비어 있으면 요청하지 않는다.
//
// 설정 제출의 세션은 같은 인스턴스의 Kratos 공개 API(layout.KratosHost:KratosPort)의 /sessions/whoami로 찾는다.
//
// RATE_LIMIT_ENABLED가 false(strconv.ParseBool로 읽는다)면 제출을 클라이언트 IP마다 세지 않는다. 없으면 센다.
//
// GUEST_ENABLED가 true(strconv.ParseBool로 읽는다)면 게스트 규칙을 켠다. 없으면 끈다. 켜면 다음을 쓴다.
//   - KRATOS_GUEST_SCHEMA_ID: Kratos의 게스트 identity schema id. 없으면 guest
//   - TURNSTILE_SECRET_KEY: Turnstile siteverify의 비밀 키
//   - TURNSTILE_VERIFY_URL: Turnstile siteverify 주소. 없으면 https://challenges.cloudflare.com/turnstile/v0/siteverify
//
// GUEST_ENABLED=true인데 KRATOS_GUEST_SCHEMA_ID나 TURNSTILE_SECRET_KEY가 비었으면 시작하지 않는다.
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
	if flag("RATE_LIMIT_ENABLED", true) {
		limiter = policy.NewSubmitLimiter()
	}
	var guest *policy.Guest
	if flag("GUEST_ENABLED", false) {
		guest = &policy.Guest{
			SchemaID: setting("KRATOS_GUEST_SCHEMA_ID", "guest"),
			Turnstile: policy.NewTurnstile(
				setting("TURNSTILE_VERIFY_URL", "https://challenges.cloudflare.com/turnstile/v0/siteverify"),
				os.Getenv("TURNSTILE_SECRET_KEY"),
			),
		}
		if guest.SchemaID == "" || os.Getenv("TURNSTILE_SECRET_KEY") == "" {
			log.Fatal("GUEST_ENABLED=true에는 KRATOS_GUEST_SCHEMA_ID와 TURNSTILE_SECRET_KEY 값이 필요함")
		}
	}
	server := grpc.NewServer()
	extprocv3.RegisterExternalProcessorServer(server, &policy.Server{
		Courier:  policy.NewJobCourier(os.Getenv("KRATOS_COURIER_JOB")),
		Limiter:  limiter,
		Sessions: policy.NewSessionLookup("http://" + net.JoinHostPort(layout.KratosHost, strconv.Itoa(layout.KratosPort))),
		Guest:    guest,
	})
	log.Fatal(server.Serve(lis))
}

// flag는 환경 변수 name을 strconv.ParseBool로 읽는다. 없거나 비었으면 fallback이다
func flag(name string, fallback bool) bool {
	v := os.Getenv(name)
	if v == "" {
		return fallback
	}
	enabled, err := strconv.ParseBool(v)
	if err != nil {
		log.Fatalf("%s를 읽을 수 없음: %v", name, err)
	}
	return enabled
}

// setting은 환경 변수 name의 값이다. 없으면 fallback이다(빈 값으로 두면 빈 값이다)
func setting(name, fallback string) string {
	if v, ok := os.LookupEnv(name); ok {
		return v
	}
	return fallback
}
