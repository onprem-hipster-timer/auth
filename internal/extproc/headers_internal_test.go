package extproc

import (
	"testing"

	"github.com/stretchr/testify/require"

	"google.golang.org/protobuf/types/known/structpb"
)

func sourceAddress(address string) map[string]*structpb.Struct {
	return map[string]*structpb.Struct{"envoy.filters.http.ext_proc": {Fields: map[string]*structpb.Value{
		"source.address": structpb.NewStringValue(address),
	}}}
}

func TestClientIP(t *testing.T) {
	cases := []struct{ name, address, want string }{
		{"source.address의 IP를 쓴다", "198.51.100.2:5123", "198.51.100.2"},
		{"IPv6 source.address의 IP를 쓴다", "[2001:db8::1]:5123", "2001:db8::1"},
		{"source.address에 포트가 없으면 그대로 쓴다", "198.51.100.2", "198.51.100.2"},
		{"source.address가 없으면 빈 값이다", "", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			require.Equal(t, c.want, clientIP(sourceAddress(c.address)))
		})
	}
}
