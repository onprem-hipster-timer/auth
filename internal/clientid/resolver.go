package clientid

import (
	"context"
	"io"
	"log"
	"net"
	"strconv"

	"github.com/onprem-hipster-timer/auth/internal/clientid/internal/doh"
	"github.com/onprem-hipster-timer/auth/internal/config/envvar"
	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// ListenResolver는 layout.ResolverHost:ResolverPort의 UDP로 받은 DNS 질의를 opts.ResolverURL(비어 있으면
// CLIENT_ID_METADATA_RESOLVER)에 DNS over HTTPS로 넘긴다(doh.Client.Forward). Smokescreen이 문서와 키의 호스트 이름을 이 주소로
// 푼다(ProxyConfig). 돌려준 값을 닫으면 멈춘다.
func ListenResolver(ctx context.Context, opts Options) (io.Closer, error) {
	endpoint := opts.ResolverURL
	if endpoint == "" {
		endpoint = envvar.ClientIDMetadataResolver.Value()
	}
	var lc net.ListenConfig
	conn, err := lc.ListenPacket(ctx, "udp", net.JoinHostPort(layout.ResolverHost, strconv.Itoa(layout.ResolverPort)))
	if err != nil {
		return nil, err
	}
	client := doh.New(endpoint, opts.RootCAs, nil, ConnectTimeout)
	go func() { log.Printf("DNS 질의 받기를 멈춤: %v", client.Forward(conn)) }()
	return conn, nil
}
