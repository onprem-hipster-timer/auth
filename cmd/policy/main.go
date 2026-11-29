// policy는 Envoy가 ext_proc로 묻는 gRPC 서버다. 127.0.0.1:9000에서 받는다.
//
// KRATOS_COURIER_JOB(예: projects/<project>/locations/<region>/jobs/kratos-courier)이 있으면 메일 제출이 성공할 때
// 그 Cloud Run 잡의 실행을 요청한다. 비어 있으면 요청하지 않는다.
//
// 설정 제출의 세션은 같은 인스턴스의 Kratos 공개 API(layout.KratosHost:KratosPort)의 /sessions/whoami로 찾는다.
//
// RATE_LIMIT_ENABLED가 false(strconv.ParseBool로 읽는다)면 제출을 클라이언트 IP마다 세지 않는다. 없으면 센다.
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
	limiter := policy.NewSubmitLimiter()
	if v := os.Getenv("RATE_LIMIT_ENABLED"); v != "" {
		enabled, err := strconv.ParseBool(v)
		if err != nil {
			log.Fatalf("RATE_LIMIT_ENABLED를 읽을 수 없음: %v", err)
		}
		if !enabled {
			limiter = nil
		}
	}
	server := grpc.NewServer()
	extprocv3.RegisterExternalProcessorServer(server, &policy.Server{
		Courier:  policy.NewJobCourier(os.Getenv("KRATOS_COURIER_JOB")),
		Limiter:  limiter,
		Sessions: policy.NewSessionLookup("http://" + net.JoinHostPort(layout.KratosHost, strconv.Itoa(layout.KratosPort))),
	})
	log.Fatal(server.Serve(lis))
}
