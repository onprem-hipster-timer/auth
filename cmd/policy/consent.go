package main

import (
	"context"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
	"github.com/onprem-hipster-timer/auth/internal/consent"
)

// consentReadHeaderTimeout은 승인 서비스가 요청 헤더를 다 받기까지 기다리는 시간이다.
const consentReadHeaderTimeout = 10 * time.Second

// serveConsent는 승인 서비스를 layout.ConsentHost:ConsentPort에서 실행한다. 환경 변수를 사용할 수 없거나 서버가 멈추면 오류를 반환한다.
func serveConsent() error {
	uiURL, err := consent.UIURLFromEnv()
	if err != nil {
		return err
	}
	var lc net.ListenConfig
	address := net.JoinHostPort(layout.ConsentHost, strconv.Itoa(layout.ConsentPort))
	lis, err := lc.Listen(context.Background(), "tcp", address)
	if err != nil {
		return err
	}
	server := &http.Server{
		Handler:           consent.New(uiURL, consent.LocalUpstreams()).Handler(),
		ReadHeaderTimeout: consentReadHeaderTimeout,
	}
	return server.Serve(lis)
}
