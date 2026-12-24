package smokescreen

import (
	"context"
	"crypto/x509"
	"io"
	"log"
	"net"
	"strconv"

	"github.com/onprem-hipster-timer/auth/internal/clientid"
	"github.com/onprem-hipster-timer/auth/internal/clientid/internal/doh"
	"github.com/onprem-hipster-timer/auth/internal/config/envvar"
	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// ListenResolver는 layout.ResolverHost:ResolverPort의 UDP로 받은 DNS 질의를 CLIENT_ID_METADATA_RESOLVER에 DNS over HTTPS로
// 넘긴다(doh.Client.Forward). Smokescreen이 문서와 키의 호스트 이름을 이 주소로 푼다(Config). roots는 DNS over HTTPS 서버의 인증서를
// 확인할 루트 인증서이고, nil이면 시스템의 루트 인증서다. 돌려준 값을 닫으면 멈춘다.
func ListenResolver(ctx context.Context, roots *x509.CertPool) (io.Closer, error) {
	var lc net.ListenConfig
	conn, err := lc.ListenPacket(ctx, "udp", net.JoinHostPort(layout.ResolverHost, strconv.Itoa(layout.ResolverPort)))
	if err != nil {
		return nil, err
	}
	client := doh.New(envvar.ClientIDMetadataResolver.Value(), roots, clientid.ConnectTimeout)
	go func() { log.Printf("DNS 질의 받기를 멈춤: %v", client.Forward(conn)) }()
	return conn, nil
}
