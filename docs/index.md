# auth

**Hipster Timer를 위한 인증 서버 | 게스트 계정 지원**

[![Go](https://img.shields.io/badge/Go-00ADD8?style=flat-square&logo=go&logoColor=white)](https://go.dev)
[![Envoy](https://img.shields.io/badge/Envoy-AC6199?style=flat-square&logo=envoyproxy&logoColor=white)](https://www.envoyproxy.io)
[![Ory Kratos](https://img.shields.io/badge/Ory-Kratos-5528FF?style=flat-square&logo=ory&logoColor=white)](https://www.ory.com/kratos)
[![Ory Hydra](https://img.shields.io/badge/Ory-Hydra-5528FF?style=flat-square&logo=ory&logoColor=white)](https://www.ory.com/hydra)
[![Docker](https://img.shields.io/badge/Docker-Compose-2496ED?style=flat-square&logo=docker&logoColor=white)](https://docs.docker.com/compose/)

```mermaid
flowchart LR
    client[클라이언트] --> envoy
    subgraph compose[Docker Compose]
        envoy["Envoy<br/>요청 수신과 전달"]
        policy["policy 서비스 (Go)<br/>요청 검사, 요청 제한, 접근 기록"]
        kratos["Ory Kratos<br/>회원 가입, 로그인, 세션, 메일 발송"]
        hydra["Ory Hydra<br/>OAuth 2.0, OpenID Connect"]
        envoy -- "검사" --> policy
        envoy -- "/identity/ 하위 경로" --> kratos
        envoy -- "나머지 경로" --> hydra
    end
```

- **게스트 계정**: 이메일 없이 만드는 임시 계정입니다. 게스트 로그인에는 Turnstile 검증을 요구하고, 게스트는 이름만 변경할 수 있으며, 게스트 주소로는 이메일 인증이나 계정 복구를 요청할 수 없습니다.
- **회원 계정 보호**: 비밀번호는 메일로 받은 복구 코드로 본인 확인을 마친 세션에서만 변경할 수 있습니다. IP, 식별자, 계정 단위로 요청 횟수를 제한하고, 로그인과 회원 가입 기록을 남깁니다.
- **토큰 방식**: 쿠키를 사용하지 않습니다. 클라이언트는 Kratos의 API 플로우와 세션 토큰을 사용합니다.

## 적용 가이드

서비스를 설치하고 운영하는 분을 위한 문서입니다.

- [설치](operate/running.md): 배포 파일 복사, 값 설정, 실행, 동작 확인
- [구성과 요청 경로](operate/architecture.md): 컨테이너 구성, 포트, 경로 구분, 요청 처리 흐름
- [설정](operate/configuration.md): policy 서비스의 환경 변수, Kratos와 Hydra 설정
- [제한과 응답](operate/limits.md): 시간 및 본문 크기 제한, 검사 순서, 요청 제한, 오류 응답
- [로그와 외부 호출](operate/logs-and-outbound.md): 접근 기록, 오류 로그, policy 서비스의 외부 호출
- [이미지와 Envoy 설정](operate/build.md): policy 이미지 빌드, Envoy 설정 파일
- [버전 갱신](operate/upgrades.md): Envoy, Kratos, Hydra, policy 이미지의 버전 갱신

## 기여 가이드

코드를 수정하는 분을 위한 문서입니다.

- [저장소 구조](contribute/structure.md): 디렉터리, 프로세스, 요청 제한 저장소
- [검사 실행](contribute/checks.md): CI 검사, 통합 테스트, 문서 빌드
- [규칙 추가와 변경](contribute/rules.md): 검사 단계의 순서, 테스트, 변경에 따르는 작업
- [의존성 갱신](contribute/dependencies.md): Dependabot, 수동 갱신 항목
