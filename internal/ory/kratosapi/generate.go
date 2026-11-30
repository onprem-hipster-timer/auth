// Package kratosapi는 Kratos API의 요청·응답 타입이다. deploy/compose.yaml에 고정한 Kratos 버전의 OpenAPI 명세에서
// 생성한다. 타입만 두고 호출은 하지 않는다.
//
// api.json은 원본 명세에서 쓰는 스키마만 cmd/apispec으로 남긴 것이고(제출 본문 스키마는 필수 표시를 빼고 자유 형식 객체를
// jsontext.Value로 둔다. 필수 여부는 Kratos가 확인한다), kratosapi.gen.go는 api.json에서 oapi-codegen으로
// 생성한 것이다. 둘 다 손으로 고치지 않는다.
//
//   - 원본: https://raw.githubusercontent.com/ory/kratos/v26.2.0/spec/api.json (태그 v26.2.0)
//   - 원본 SHA-256: f258cd011bfd9fc6c7589e60db992245fa1bb00dfc731b20bee9924b83855cc7
//
// 저장소 루트에서 다음 명령으로 다시 만든다. 원본 파일은 커밋하지 않는다.
//
//	curl -sSfL -o kratos-api.json https://raw.githubusercontent.com/ory/kratos/v26.2.0/spec/api.json
//	go run ./cmd/apispec \
//	  -sha256 f258cd011bfd9fc6c7589e60db992245fa1bb00dfc731b20bee9924b83855cc7 \
//	  -schemas session,identity \
//	  -schemas updateLoginFlowBody,updateRegistrationFlowBody,updateSettingsFlowBody \
//	  -schemas updateVerificationFlowBody,updateRecoveryFlowBody \
//	  -submit updateLoginFlowBody,updateRegistrationFlowBody,updateSettingsFlowBody \
//	  -submit updateVerificationFlowBody,updateRecoveryFlowBody \
//	  kratos-api.json internal/ory/kratosapi/api.json
//	go generate ./internal/ory/kratosapi
package kratosapi

//go:generate go run github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@v2.9.0 -config oapi-codegen.yaml api.json
