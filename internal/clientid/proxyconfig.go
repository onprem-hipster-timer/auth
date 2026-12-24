package clientid

import "github.com/onprem-hipster-timer/auth/internal/clientid/internal/proxy"

// ProxyConfig는 문서와 클라이언트의 키를 가져오는 연결이 거치는 Smokescreen의 설정 파일이다. 연결은 ConnectTimeout까지 기다리고, CONNECT 터널은
// 동시에 MaxConcurrentFetches개까지 열며, 가져오기가 받지 않는 주소로는 연결하지 않는다(proxy.Config).
func ProxyConfig() []byte {
	return proxy.Config(ConnectTimeout, MaxConcurrentFetches)
}
