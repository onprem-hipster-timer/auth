# auth

**Hipster Timer를 위한 인증 서버 | 게스트 계정 지원**

[![Go](https://img.shields.io/badge/Go-00ADD8?style=flat-square&logo=go&logoColor=white)](https://go.dev)
[![Envoy](https://img.shields.io/badge/Envoy-AC6199?style=flat-square&logo=envoyproxy&logoColor=white)](https://www.envoyproxy.io)
[![Ory Kratos](https://img.shields.io/badge/Ory-Kratos-5528FF?style=flat-square&logo=ory&logoColor=white)](https://www.ory.com/kratos)
[![Ory Hydra](https://img.shields.io/badge/Ory-Hydra-5528FF?style=flat-square&logo=ory&logoColor=white)](https://www.ory.com/hydra)
[![Docker](https://img.shields.io/badge/Docker-Compose-2496ED?style=flat-square&logo=docker&logoColor=white)](https://docs.docker.com/compose/)

```mermaid
flowchart TB
    client(["클라이언트"])
    subgraph compose["Docker Compose"]
        envoy["<b>Envoy</b><br/>요청 수신과 전달"]
        policy["<b>policy 서비스 · Go</b><br/>요청 검사 · 요청 제한<br/>접근 기록"]
        consent["<b>승인 서비스 · Go</b><br/>승인 처리 · 토큰 클레임"]
        hydra["<b>Ory Hydra</b><br/>OAuth 2.0 · OpenID Connect"]
        kratos["<b>Ory Kratos</b><br/>회원 가입 · 로그인<br/>세션 · 메일 발송"]
    end
    subgraph external["외부 서비스"]
        turnstile{{"<b>Turnstile</b><br/>게스트 검증 · 선택"}}
        hook{{"<b>메일 제출 훅</b><br/>메일 발송 알림 · 선택"}}
        smtp[/"<b>SMTP 서버</b><br/>인증 · 복구 메일"/]
        db[("<b>데이터베이스</b><br/>계정 · 세션 · 토큰")]
    end

    client -->|"1. 요청"| envoy
    envoy -->|"3. 전달(나머지 경로)"| hydra
    envoy -->|"3. 전달(/consent)"| consent
    envoy -->|"3. 전달(/identity/ 하위 경로)"| kratos
    envoy <-->|"2. 요청 허용 여부 확인"| policy
    policy ~~~ hydra
    policy -->|"세션 조회"| kratos
    policy -.-> turnstile
    policy -.-> hook
    kratos ~~~ hook
    hydra --> db
    kratos --> db
    kratos --> smtp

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
    style compose fill:transparent,stroke:#2496ED,stroke-width:2px,stroke-dasharray:6 4
    style external fill:transparent,stroke:#B0BEC5,stroke-width:1px,stroke-dasharray:3 3
```

- **게스트 계정**(이메일 없이 만드는 임시 계정)을 지원합니다. 게스트 로그인에는 Turnstile 검증을 요구하고, 게스트는 이름만 변경할 수 있으며, 게스트 주소로는 이메일 인증이나 계정 복구를 요청할 수 없습니다.
- **회원 계정**의 비밀번호는 메일로 받은 복구 코드로 본인 확인을 마친 세션에서만 변경할 수 있습니다. IP, 식별자, 계정 단위로 요청 횟수를 제한하고, 로그인과 회원 가입 기록을 남깁니다.
- **OAuth 2.0 인가 코드 Flow**(PKCE)로 로그인합니다. 회원, 게스트, 외부 클라이언트가 같은 순서로 토큰을 받고, 애플리케이션 서버는 issuer 하나로 토큰을 검증합니다.

## 프로젝트 구조

<!-- structure:start -->
```text
auth/
├── cmd/
│   ├── policy/           # policy 서비스 실행 파일(ext_proc gRPC 서버, 승인 서비스, 설정 생성 명령)
│   ├── envoyconfig/      # 기본 Envoy 설정 파일 생성
│   ├── docgen/           # 문서에 들어가는 표 생성
│   └── apispec/          # Kratos, Hydra OpenAPI 명세를 타입 생성에 쓰는 형태로 변환
├── internal/
│   ├── policy/           # 요청 검사 규칙, 요청 제한 기준, 메일 제출·접근 기록 대상
│   │   └── internal/submission/  # 제출 본문 읽기와 다시 만들기
│   ├── consent/          # 승인 요청 처리, 토큰 클레임
│   │   └── internal/     # hydra(승인 요청 조회, 수락, 거부), kratosadmin(identity 조회)
│   ├── extproc/          # ext_proc gRPC 서버(동작별 테스트는 extproctest/)
│   ├── apierror/         # 거절 응답의 형식과 목록
│   ├── ory/              # Kratos, Hydra와 주고받는 값
│   │   ├── kratosapi/    # Kratos API 타입(OpenAPI 명세에서 생성)
│   │   ├── hydraapi/     # Hydra API 타입(OpenAPI 명세에서 생성)
│   │   └── whoami/       # Kratos 세션 조회
│   ├── adapter/          # 외부 호출과 기록
│   │   ├── ratelimit/    # 요청 제한 집계 저장소
│   │   ├── turnstile/    # Turnstile 토큰 확인
│   │   ├── mailhook/     # 메일 제출 훅 호출
│   │   ├── accesslog/    # 접근 기록 쓰기
│   │   └── outbound/     # 외부 호출용 HTTP 클라이언트
│   ├── config/           # 설정 값과 설정 파일 생성
│   │   ├── envvar/       # 환경 변수 이름, 기본값, 설명
│   │   ├── layout/       # 주소, 포트, 경로, Envoy 제한 값
│   │   ├── envoyconfig/  # Envoy 설정 생성
│   │   └── kratosconfig/ # Kratos 추가 설정 생성
│   └── structcheck/      # 소스 구조 규칙 검사
├── deploy/               # 배포 파일
│   ├── compose.yaml      # 컨테이너 구성
│   ├── env.example       # 설정 항목
│   ├── envoy.json        # 기본 Envoy 설정(생성 파일)
│   ├── kratos/           # Kratos 설정, identity schema
│   └── hydra/            # Hydra 설정
├── integration/          # 통합 테스트(실제 Envoy, Kratos, Hydra)
├── docs/                 # 문서
│   ├── start/            # 설치, 버전 갱신
│   ├── flow/             # 요청 경로, 로그인, 검사 순서
│   ├── integrate/        # 클라이언트 앱, 로그인 화면, 애플리케이션 서버 연동
│   ├── features/         # 기능별 설정과 동작
│   ├── reference/        # 환경 변수, 포트, 응답, 로그, 설정 파일
│   ├── contribute/       # 기여 가이드
│   └── _generated/       # 표(생성 파일)
├── .github/              # CI, 의존성 자동 갱신
├── .golangci.yml         # 린터 설정
└── mkdocs.yml            # 문서 사이트 설정
```
<!-- structure:end -->

## 문서

- [설치](docs/start/install.md)
- [연동](docs/integrate/client.md) (클라이언트 앱, 로그인 화면, 애플리케이션 서버)
- [참조](docs/reference/env.md) (환경 변수, 포트, 응답, 로그, 설정 파일)
- [기여 가이드](docs/contribute/structure.md) (저장소 구조, 검사 실행, 규칙 추가)
