package envoyconfig

import (
	"errors"

	hcmv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/network/http_connection_manager/v3"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/anypb"
)

func typed(m proto.Message) *hcmv3.HttpFilter_TypedConfig {
	return &hcmv3.HttpFilter_TypedConfig{TypedConfig: mustAny(m)}
}

// mustAny는 m을 Any로 감싼다. 이 패키지가 만드는 메시지는 항상 직렬화할 수 있으므로 실패하면 패닉한다.
func mustAny(m proto.Message) *anypb.Any {
	a, err := anypb.New(m)
	if err != nil {
		panic(errors.Join(errors.New("메시지를 Any로 변환할 수 없음"), err))
	}
	return a
}
