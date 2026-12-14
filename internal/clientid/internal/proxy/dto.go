package proxy

// smokescreenConfig는 Smokescreen의 설정 파일(--config-file)에 쓰는 값이다.
type smokescreenConfig struct {
	IP                          string   `json:"ip"`
	Port                        int      `json:"port"`
	ConnectTimeout              string   `json:"connect_timeout"`
	MaxConcurrentConnectTunnels int      `json:"max_concurrent_connect_tunnels"`
	DenyRanges                  []string `json:"deny_ranges"`
}
