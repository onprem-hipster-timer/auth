package main

import (
	"context"
	"log"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
	"github.com/onprem-hipster-timer/auth/internal/extproc/hooktoken"
)

// serveHookClient는 hook-client(internal/extproc/hooktoken)를 layout.HookClientHost:HookClientPort에서 실행한다. config가 쓴
// 훅 클라이언트 파일을 읽는다. KRATOS_HOOK_URL을 설정하지 않아 파일이 비어 있으면 서비스를 실행하지 않고 종료 신호를 기다린 뒤
// nil을 반환한다. 파일을 사용할 수 없거나 서버가 멈추면 오류를 반환한다.
func serveHookClient() error {
	client, err := os.ReadFile(filepath.Join(layout.HookClientDir, layout.HookClientFile))
	if err != nil {
		return err
	}
	if len(client) == 0 {
		log.Print("훅 클라이언트 파일이 비어 있어(KRATOS_HOOK_URL 미설정) hook-client를 실행하지 않음")
		ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
		defer stop()
		<-ctx.Done()
		return nil
	}
	tokens, err := hooktoken.New(client, hooktoken.LocalHydra())
	if err != nil {
		return err
	}
	var lc net.ListenConfig
	address := net.JoinHostPort(layout.HookClientHost, strconv.Itoa(layout.HookClientPort))
	lis, err := lc.Listen(context.Background(), "tcp", address)
	if err != nil {
		return err
	}
	return hooktoken.NewGRPCServer(tokens).Serve(lis)
}
