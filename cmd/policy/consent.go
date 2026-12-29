package main

import (
	"context"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/onprem-hipster-timer/auth/internal/clientid/clientconfig"
	"github.com/onprem-hipster-timer/auth/internal/config/layout"
	"github.com/onprem-hipster-timer/auth/internal/consent"
)

// consentReadHeaderTimeout은 인가 서비스가 요청 헤더를 다 받기까지 기다리는 시간이다.
const consentReadHeaderTimeout = 10 * time.Second

// serveConsent는 인가 서비스를 layout.ConsentHost:ConsentPort에서 실행한다. 환경 변수를 사용할 수 없거나 서버가 멈추면 오류를 반환한다.
func serveConsent() error {
	uiURL, exempt, err := consentFromEnv()
	if err != nil {
		return err
	}
	settings, err := clientconfig.FromEnv()
	if err != nil {
		return err
	}
	var lc net.ListenConfig
	address := net.JoinHostPort(layout.ConsentHost, strconv.Itoa(layout.ConsentPort))
	lis, err := lc.Listen(context.Background(), "tcp", address)
	if err != nil {
		return err
	}
	service := consent.New(uiURL, consent.LocalUpstreams())
	service.ClientIDs = settings
	service.SecondFactorExempt = exempt
	server := &http.Server{
		Handler:           service.Handler(),
		ReadHeaderTimeout: consentReadHeaderTimeout,
	}
	return server.Serve(lis)
}

// consentFromEnv는 CONSENT_UI_URL과 SECOND_FACTOR_EXEMPT_IDENTITIES를 읽는다. policy config도 이 함수로 두 값을 검사한다.
func consentFromEnv() (uiURL string, exempt []string, err error) {
	if uiURL, err = consent.UIURLFromEnv(); err != nil {
		return "", nil, err
	}
	exempt, err = consent.SecondFactorExemptFromEnv()
	return uiURL, exempt, err
}
