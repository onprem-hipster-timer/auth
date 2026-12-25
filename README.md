# auth

**Hipster Timer를 위한 인증 서버 | 게스트 계정 지원**

[![Go](https://img.shields.io/badge/Go-00ADD8?style=flat-square&logo=go&logoColor=white)](https://go.dev)
[![Envoy](https://img.shields.io/badge/Envoy-AC6199?style=flat-square&logo=envoyproxy&logoColor=white)](https://www.envoyproxy.io)
[![Ory Kratos](https://img.shields.io/badge/Ory-Kratos-5528FF?style=flat-square&logo=ory&logoColor=white)](https://www.ory.com/kratos)
[![Ory Hydra](https://img.shields.io/badge/Ory-Hydra-5528FF?style=flat-square&logo=ory&logoColor=white)](https://www.ory.com/hydra)
[![Docker](https://img.shields.io/badge/Docker-Compose-2496ED?style=flat-square&logo=docker&logoColor=white)](https://docs.docker.com/compose/)
[![Kubernetes](https://img.shields.io/badge/Kubernetes-beta-326CE5?style=flat-square&logo=kubernetes&logoColor=white)](https://kubernetes.io)

```mermaid
flowchart TB
    client(["클라이언트"])
    subgraph ns["네트워크 네임스페이스"]
        envoy["<b>Envoy</b><br/>요청 수신과 전달<br/>요청 제한 · 접근 로그"]
        kratos["<b>Kratos</b><br/>계정 · 로그인 · 세션"]
        consent["<b>인가 서비스</b><br/>인가 요청 처리 · 토큰 클레임"]
        policy["<b>policy 서비스</b><br/>Kratos 요청 검사<br/>Hydra 응답에 값 추가"]
        hydra["<b>Hydra</b><br/>OAuth 2.0 · 토큰"]
    end
    subgraph external["외부 서비스"]
        turnstile{{"<b>Turnstile</b><br/>선택"}}
        hook{{"<b>메일 제출 훅</b><br/>선택"}}
        db[("<b>데이터베이스</b>")]
        smtp[/"<b>SMTP 서버</b>"/]
    end

    client --> envoy
    kratos --> smtp
    envoy -->|"/consent"| consent
    policy -.-> hook
    hydra --> db
    policy -.-> turnstile
    kratos --> db
    envoy -->|"/identity/"| kratos
    envoy -->|"/oauth2/ 등"| hydra
    envoy <-->|"검사<br/>ext_proc"| policy

    classDef proxy fill:transparent,stroke:#AC6199,stroke-width:2px
    classDef go fill:transparent,stroke:#00ADD8,stroke-width:2px
    classDef ory fill:transparent,stroke:#5528FF,stroke-width:2px
    classDef infra fill:transparent,stroke:#607D8B,stroke-width:2px
    classDef opt fill:transparent,stroke:#F38020,stroke-width:2px,stroke-dasharray:5 4
    class envoy proxy
    class policy,consent go
    class kratos,hydra ory
    class db,smtp infra
    class turnstile,hook opt
    style ns fill:transparent,stroke:#2496ED,stroke-width:2px,stroke-dasharray:6 4
    style external fill:transparent,stroke:#B0BEC5,stroke-width:1px,stroke-dasharray:3 3
```

- **게스트 계정**(이메일 없이 만드는 임시 계정)을 지원합니다. 게스트 로그인에는 Turnstile 검증을 요구하고, 게스트는 이름만 변경할 수 있으며, 게스트 주소로는 이메일 인증이나 계정 복구를 요청할 수 없습니다.
- **회원 계정**의 비밀번호는 메일로 받은 복구 코드로 본인 확인을 마친 세션에서만 변경할 수 있습니다. 클라이언트 주소와 식별자 단위로 요청 횟수를 제한하고, 요청마다 접근 로그를 남깁니다.
- **OAuth 2.0 인가 코드 Flow**(PKCE)로 로그인합니다. 회원, 게스트, 외부 클라이언트가 같은 순서로 토큰을 받고, 애플리케이션 서버는 issuer 하나로 토큰을 검증합니다.

게스트의 애플리케이션 훅을 설정하면 별도 `hook-client` 서비스가 Envoy에 훅 요청용 토큰을 제공합니다. 전체 실행 구성과 문제별 코드 위치는 [서비스 구성과 문제 추적](https://onprem-hipster-timer.github.io/auth/contribute/services/)에서 확인할 수 있습니다.

## 프로젝트 구조

| 디렉터리 | 내용 |
| --- | --- |
| `cmd/` | 실행 파일(`policy`)과 생성 명령(`envoyconfig`, `docgen`, `apispec`) |
| `internal/policy/` | 요청 검사 규칙 |
| `internal/consent/` | 인가 서비스 |
| `internal/extproc/` | Envoy와 주고받는 ext_proc gRPC 서버(policy 서비스, `hook-client`) |
| `internal/clientid/` | URL client_id의 Client ID Metadata Document 가져오기, 읽기, 인가·토큰 요청 처리 |
| `internal/ory/` | Kratos, Hydra API 타입과 세션 조회, Hydra와 표준의 이름 변환 |
| `internal/adapter/` | Turnstile, 메일 제출 훅, HTTP 클라이언트 |
| `internal/config/` | 환경 변수, 주소와 제한 값, Envoy·Kratos·Hydra 설정 생성 |
| `tools/` | 저장소 구조 검사, 예시 화면 검사 |
| `examples/` | 예시 화면(로그인, 회원 가입, 인가 등), 화면 웹 서버 구성, 로컬 실행 구성 |
| `internal/apierror/` | 거절 응답의 형식과 목록 |
| `deploy/` | 배포 파일(Compose, Kubernetes, Kratos와 Hydra 설정, 생성된 Envoy 설정) |
| `integration/` | 실제 Envoy, Kratos, Hydra로 확인하는 통합 테스트 |
| `docs/` | 문서 |

패키지별 내용은 [저장소 구조](https://onprem-hipster-timer.github.io/auth/contribute/structure/)에 있습니다.

## 문서

문서 사이트는 <https://onprem-hipster-timer.github.io/auth/>입니다.

- [설치](https://onprem-hipster-timer.github.io/auth/start/install/), [화면 배포](https://onprem-hipster-timer.github.io/auth/start/screens/)
- [연동](https://onprem-hipster-timer.github.io/auth/integrate/client/) (클라이언트 앱, 로그인 화면, 애플리케이션 서버)
- [참조](https://onprem-hipster-timer.github.io/auth/reference/env/) (환경 변수, 포트, 응답, 로그, 설정 파일)
- [기여 가이드](https://onprem-hipster-timer.github.io/auth/contribute/structure/) (저장소 구조, 검사 실행, 규칙 추가)
- [서비스 구성과 문제 추적](https://onprem-hipster-timer.github.io/auth/contribute/services/) (처음 기여할 때 읽는 서비스 지도)
