package envoyconfig

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
)

// hookClientSecretBytes는 훅 클라이언트 비밀 값의 바이트 수다. base64url로 43자다.
const hookClientSecretBytes = 32

// HookClientFile은 hook-client가 Hydra에 등록하고 토큰을 받는 훅 클라이언트 파일(layout.HookClientFile)의 내용, 클라이언트
// 하나를 담은 JSON 목록이다. previous는 지금 있는 파일의 내용이다. 그 파일에 비밀 값이 있으면 그 값을 그대로 쓰고, 없으면 새로
// 만든다. h가 nil이면 빈 내용이다(hook-client는 빈 파일이면 실행하지 않는다).
func HookClientFile(h *KratosHook, previous []byte) ([]byte, error) {
	if h == nil {
		return nil, nil
	}
	var clients []hydraClient
	if json.Unmarshal(previous, &clients) != nil || len(clients) != 1 || clients[0].Secret == "" {
		raw := make([]byte, hookClientSecretBytes)
		if _, err := rand.Read(raw); err != nil {
			return nil, err
		}
		clients = []hydraClient{{Secret: base64.RawURLEncoding.EncodeToString(raw)}}
	}
	client, err := json.MarshalIndent([]hydraClient{{ //nolint:gosec // hook-client가 Hydra에 등록하는 비밀 값 파일이다
		ID: h.ClientID, Secret: clients[0].Secret, Name: "Kratos web hook",
		GrantTypes: []string{"client_credentials"}, ResponseTypes: []string{"token"},
		Audience: []string{h.Audience}, TokenEndpointAuthMethod: "client_secret_post",
	}}, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(client, '\n'), nil
}
