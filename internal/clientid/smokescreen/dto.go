package smokescreen

// file은 Smokescreen의 설정 파일(--config-file)에 쓰는 값이다(Config).
type file struct {
	IP                          string   `json:"ip"`
	Port                        int      `json:"port"`
	ConnectTimeout              string   `json:"connect_timeout"`
	MaxConcurrentConnectTunnels int      `json:"max_concurrent_connect_tunnels"`
	ResolverAddresses           []string `json:"resolver_addresses,omitempty"`
	DenyRanges                  []string `json:"deny_ranges"`
}
