# auth

<!-- docs:start -->
**Hipster Timer를 위한 인증 서버 | 게스트 계정 지원**

[![Go](https://img.shields.io/badge/Go-00ADD8?style=flat-square&logo=go&logoColor=white)](https://go.dev)
[![Envoy](https://img.shields.io/badge/Envoy-AC6199?style=flat-square&logo=envoyproxy&logoColor=white)](https://www.envoyproxy.io)
[![Ory Kratos](https://img.shields.io/badge/Ory-Kratos-5528FF?style=flat-square&logo=ory&logoColor=white)](https://www.ory.com/kratos)
[![Ory Hydra](https://img.shields.io/badge/Ory-Hydra-5528FF?style=flat-square&logo=ory&logoColor=white)](https://www.ory.com/hydra)
[![Docker](https://img.shields.io/badge/Docker-Compose-2496ED?style=flat-square&logo=docker&logoColor=white)](https://docs.docker.com/compose/)

```mermaid
flowchart LR
    client(["클라이언트"])
    subgraph compose["Docker Compose"]
        envoy["<b>Envoy</b><br/>요청 수신과 전달"]
        policy["<b>policy 서비스 · Go</b><br/>요청 검사 · 요청 제한<br/>접근 기록"]
        kratos["<b>Ory Kratos</b><br/>회원 가입 · 로그인<br/>세션 · 메일 발송"]
        hydra["<b>Ory Hydra</b><br/>OAuth 2.0<br/>OpenID Connect"]
    end
    db[("데이터베이스")]
    smtp["SMTP 서버"]
    optional["Turnstile<br/>메일 제출 훅"]

    client --> envoy
    envoy <-->|"1. 검사 요청과 결과"| policy
    policy -->|"세션 조회"| kratos
    envoy -->|"2. /identity/ 하위 경로"| kratos
    envoy -->|"2. 나머지 경로"| hydra
    kratos --> db
    hydra --> db
    kratos --> smtp
    policy -.->|"선택 기능"| optional

    classDef proxy fill:transparent,stroke:#AC6199,stroke-width:2px
    classDef go fill:transparent,stroke:#00ADD8,stroke-width:2px
    classDef ory fill:transparent,stroke:#5528FF,stroke-width:2px
    class envoy proxy
    class policy go
    class kratos,hydra ory
    style compose fill:transparent,stroke:#2496ED,stroke-width:2px,stroke-dasharray:6 4
```

- **게스트 계정**: 이메일 없이 만드는 임시 계정입니다. 게스트 로그인에는 Turnstile 검증을 요구하고, 게스트는 이름만 변경할 수 있으며, 게스트 주소로는 이메일 인증이나 계정 복구를 요청할 수 없습니다.
- **회원 계정 보호**: 비밀번호는 메일로 받은 복구 코드로 본인 확인을 마친 세션에서만 변경할 수 있습니다. IP, 식별자, 계정 단위로 요청 횟수를 제한하고, 로그인과 회원 가입 기록을 남깁니다.
- **토큰 방식**: 쿠키를 사용하지 않습니다. 클라이언트는 Kratos의 API 플로우와 세션 토큰을 사용합니다.
<!-- docs:end -->

## 문서

- [적용 가이드](docs/operate/running.md): 설치, 설정, 운영
- [기여 가이드](docs/contribute/structure.md): 저장소 구조, 검사 실행, 규칙 추가
