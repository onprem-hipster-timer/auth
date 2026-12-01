// Package typedconfig는 Envoy 설정 메시지를 typed_config 자리에 넣는 Any로 감싼다.
package typedconfig

import (
	"errors"

	hcmv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/network/http_connection_manager/v3"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/anypb"
)

// Any는 m을 Any로 감싼다. envoyconfig가 만드는 메시지는 항상 직렬화할 수 있으므로 실패하면 패닉한다.
func Any(m proto.Message) *anypb.Any {
	a, err := anypb.New(m)
	if err != nil {
		panic(errors.Join(errors.New("메시지를 Any로 변환할 수 없음"), err))
	}
	return a
}

// Filter는 설정 m으로 동작하는 name이라는 HTTP 필터다.
func Filter(name string, m proto.Message) *hcmv3.HttpFilter {
	return &hcmv3.HttpFilter{Name: name, ConfigType: &hcmv3.HttpFilter_TypedConfig{TypedConfig: Any(m)}}
}
