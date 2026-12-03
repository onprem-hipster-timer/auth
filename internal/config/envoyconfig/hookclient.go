package envoyconfig

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"

	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	tlsv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/transport_sockets/tls/v3"
	discoveryv3 "github.com/envoyproxy/go-control-plane/envoy/service/discovery/v3"
	"google.golang.org/protobuf/types/known/anypb"

	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig/internal/typedconfig"
	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// hookClientSecretBytes는 훅 클라이언트 비밀 값의 바이트 수다. base64url로 43자다.
const hookClientSecretBytes = 32

// HookClientFiles는 훅 리스너가 토큰을 받는 Hydra 클라이언트의 파일(layout.HookClientDir 안의 이름 → 내용)이다. 훅 리스너는
// layout.HookClientSecretFile(SDS)의 비밀 값으로 토큰을 받고, hook-client 컨테이너는 layout.HookClientIDFile의 id로 Hydra의
// 클라이언트를 지운 뒤 layout.HookClientFile(hydra import oauth2-client가 읽는 목록)로 다시 만든다. previous는 지금 있는
// layout.HookClientFile의 내용이다. 그 파일에 비밀 값이 있으면 그 값을 그대로 쓰고, 없으면 새로 만든다. 같은 값으로 config를 다시
// 실행해도 다시 시작하지 않은 Envoy, Hydra와 비밀 값이 어긋나지 않는다. h가 nil이면 같은 파일을 빈 내용으로 돌려준다(hook-client
// 컨테이너는 빈 layout.HookClientFile이면 아무것도 하지 않는다).
func HookClientFiles(h *KratosHook, previous []byte) (map[string][]byte, error) {
	if h == nil {
		return map[string][]byte{
			layout.HookClientSecretFile: nil, layout.HookClientFile: nil, layout.HookClientIDFile: nil,
		}, nil
	}
	var clients []hydraClient
	if json.Unmarshal(previous, &clients) != nil || len(clients) != 1 || clients[0].Secret == "" {
		raw := make([]byte, hookClientSecretBytes)
		if _, err := rand.Read(raw); err != nil {
			return nil, err
		}
		clients = []hydraClient{{Secret: base64.RawURLEncoding.EncodeToString(raw)}}
	}
	secret := clients[0].Secret
	sds, err := indent(&discoveryv3.DiscoveryResponse{Resources: []*anypb.Any{typedconfig.Any(&tlsv3.Secret{
		Name: hookSecretName,
		Type: &tlsv3.Secret_GenericSecret{GenericSecret: &tlsv3.GenericSecret{
			Secret: &corev3.DataSource{Specifier: &corev3.DataSource_InlineString{InlineString: secret}},
		}},
	})}})
	if err != nil {
		return nil, err
	}
	client, err := json.MarshalIndent([]hydraClient{{ //nolint:gosec // hook-client 컨테이너가 Hydra에 등록하는 비밀 값 파일이다
		ID: h.ClientID, Secret: secret, Name: "Kratos web hook",
		GrantTypes: []string{"client_credentials"}, ResponseTypes: []string{"token"},
		Audience: []string{h.Audience}, TokenEndpointAuthMethod: "client_secret_post",
	}}, "", "  ")
	if err != nil {
		return nil, err
	}
	return map[string][]byte{
		layout.HookClientSecretFile: sds,
		layout.HookClientFile:       append(client, '\n'),
		layout.HookClientIDFile:     []byte(h.ClientID),
	}, nil
}
