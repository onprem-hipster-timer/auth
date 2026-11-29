// policy는 Envoy가 ext_proc로 묻는 gRPC 서버다. 127.0.0.1:9000에서 받는다.
//
// KRATOS_COURIER_JOB(예: projects/<project>/locations/<region>/jobs/kratos-courier)이 있으면 메일 제출이 성공할 때
// 그 Cloud Run 잡의 실행을 요청한다. 비어 있으면 요청하지 않는다.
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
	server := grpc.NewServer()
	extprocv3.RegisterExternalProcessorServer(server, &policy.Server{
		Courier: policy.NewJobCourier(os.Getenv("KRATOS_COURIER_JOB")),
	})
	log.Fatal(server.Serve(lis))
}
