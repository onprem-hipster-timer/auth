// Package hydraapi는 Hydra API의 요청·응답 타입이다. deploy/compose.yaml에 고정한 Hydra 버전의 OpenAPI 명세에서
// 생성한다. 타입만 두고 호출은 하지 않는다.
//
// api.json은 원본 명세에서 쓰는 스키마만 cmd/apispec으로 남긴 것이고, hydraapi.gen.go는 api.json에서 oapi-codegen으로
// 생성한 것이다. 둘 다 손으로 고치지 않는다.
//
//   - 원본: https://raw.githubusercontent.com/ory/hydra/v26.2.0/spec/api.json (태그 v26.2.0)
//   - 원본 SHA-256: aa95a73bb14a90b8f2ce1f852cc41418cdbef3ac3bdedc09a48df0bc97a40540
//
// 저장소 루트에서 다음 명령으로 다시 만든다. 원본 파일은 커밋하지 않는다.
//
//	curl -sSfL -o hydra-api.json https://raw.githubusercontent.com/ory/hydra/v26.2.0/spec/api.json
//	go run ./cmd/apispec \
//	  -sha256 aa95a73bb14a90b8f2ce1f852cc41418cdbef3ac3bdedc09a48df0bc97a40540 \
//	  -schemas oAuth2ConsentRequest,oAuth2RedirectTo,oAuth2LogoutRequest,oAuth2ConsentSession \
//	  hydra-api.json internal/ory/hydraapi/api.json
//	go generate ./internal/ory/hydraapi
package hydraapi

//go:generate go run github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@v2.9.0 -config oapi-codegen.yaml api.json
