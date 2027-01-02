# 저장소 구조

<!-- structure-reviewed: 4b2320df8ce6 -->

## 서비스 구조

`cmd/policy`는 policy 서비스, 인가 서비스, `hook-client`를 실행합니다. 세 서비스는 별도 프로세스이며 공용 패키지를 사용합니다.

처음 기여한다면 [서비스 구성과 문제 추적](services.md)에서 실행 구성과 호출 순서를 먼저 확인하세요.

```mermaid
flowchart TB
    cmd(["<span style='color:#ffffff'><b>cmd/policy</b><br/>실행 파일</span>"])

    subgraph check["요청 검사"]
        direction LR
        extproc["<b>extproc</b><br/>Envoy와 주고받는 gRPC"]
        policy["<b>policy</b><br/>검사 규칙"]
        submission["<b>submission</b><br/>제출 본문 읽기"]
        inspect["<b>inspect</b><br/>경로, 식별자, 세션 값"]
        extproc --> policy
        policy --> submission
        policy --> inspect
    end

    subgraph approve["인가"]
        direction LR
        consent["<b>consent</b><br/>인가 서비스"]
        admin["<b>hydra, kratosadmin</b><br/>관리 API 호출"]
        urlclient["<b>urlclient</b><br/>URL client_id의<br/>인가 화면 값, scope,<br/>2단계 인증 확인"]
        approvals["<b>approvals, accessrecord,<br/>reply, identityclaims,<br/>refreshhook</b><br/>승인 목록과 철회,<br/>계정 접근 기록,<br/>응답 쓰기, 계정 클레임,<br/>리프레시 토큰 훅"]
        consent --> admin
        consent --> urlclient
        consent --> approvals
    end

    subgraph metadata["client_id 문서"]
        direction LR
        oauthflow["<b>oauthflow</b><br/>URL client_id의<br/>인가·토큰 요청"]
        clientconfig["<b>clientconfig</b><br/>믿는 클라이언트와<br/>scope 설정"]
        clientid["<b>clientid</b><br/>문서 가져오기, 읽기"]
        hydraclient["<b>cache, hydraclient</b><br/>문서 캐시와 가져오기 상한,<br/>Hydra 클라이언트 등록"]
        urlshape["<b>urlshape, doh</b><br/>주소 모양,<br/>DNS over HTTPS"]
        tempclaudecoderedirect["<b>tempclaudecoderedirect</b><br/>포트 없는 localhost<br/>redirect URI"]
        tempchatgptappauth["<b>tempchatgptappauth</b><br/>ChatGPT 앱별<br/>클라이언트의 인증"]
        smokescreen["<b>smokescreen</b><br/>Smokescreen 설정,<br/>DNS 질의 전달"]
        oauthflow --> clientconfig
        oauthflow --> clientid
        oauthflow --> tempclaudecoderedirect
        oauthflow --> tempchatgptappauth
        oauthflow --> hydraclient
        clientid --> hydraclient
        clientid --> urlshape
        smokescreen --> clientid
        smokescreen --> urlshape
    end

    subgraph shared["공용 패키지 | 위의 묶음이 모두 사용"]
        direction LR
        apierror["<b>apierror</b><br/>거절 응답 목록"]
        ory["<b>ory/</b><br/>Kratos, Hydra 타입과<br/>세션 조회, 표준 이름"]
        adapter["<b>adapter/</b><br/>외부 호출"]
        config["<b>config/</b><br/>설정 값"]
        apierror ~~~ ory ~~~ adapter ~~~ config
    end

    cmd --> check
    hooktoken["<b>hooktoken</b><br/>hook-client · 훅 요청 토큰"]
    cmd --> hooktoken
    cmd --> approve
    check --> metadata
    approve --> metadata
    metadata ~~~ shared

    classDef entry fill:#00695c,stroke:#004d40,color:#ffffff
    classDef service fill:#e0f2f1,stroke:#00897b,color:#004d40
    classDef inner fill:#ffffff,stroke:#00897b,stroke-dasharray:4 3,color:#004d40
    classDef common fill:#eceff1,stroke:#78909c,color:#263238
    class cmd entry
    class extproc,policy,consent,hooktoken service
    class clientid service
    class oauthflow,clientconfig,smokescreen,tempclaudecoderedirect,tempchatgptappauth service
    class submission,inspect,admin,urlclient,approvals,urlshape,hydraclient inner
    class apierror,ory,adapter,config common
    style check fill:#f4fbfa,stroke:#b2dfdb,color:#004d40
    style approve fill:#f4fbfa,stroke:#b2dfdb,color:#004d40
    style metadata fill:#f4fbfa,stroke:#b2dfdb,color:#004d40
    style shared fill:#fafafa,stroke:#cfd8dc,color:#37474f
```

| 표시 | 뜻 |
| --- | --- |
| 진한 상자 | 실행 파일 |
| 채운 상자 | 서비스가 하는 일을 맡은 패키지 |
| 점선 상자 | 한 패키지만 쓰는 패키지(그 패키지의 `internal/` 아래) |
| 회색 상자 | 공용 패키지 |

공용 패키지를 사용하는 쪽은 다음과 같습니다. 이 표와 아래의 패키지 목록은 `go list`의 결과로 생성합니다.

{% include-markdown "../_generated/packages.md" start="<!-- packages:usage:start -->" end="<!-- packages:usage:end -->" %}

공용 패키지 사이의 import는 다음과 같습니다.

{% include-markdown "../_generated/packages.md" start="<!-- packages:shared-imports:start -->" end="<!-- packages:shared-imports:end -->" %}

## 최상위 디렉터리

| 디렉터리 | 내용 |
| --- | --- |
| `cmd/` | 실행 파일과 생성 명령 |
| `internal/` | 서비스의 코드 |
| `tools/` | 저장소를 검사하는 도구 |
| `examples/` | 운영자가 복사해 쓰는 예시 화면, 화면 웹 서버 구성, 로컬 실행 구성 |
| `deploy/` | 배포 파일(Compose, Kubernetes, Kratos와 Hydra 설정, 생성된 Envoy 설정) |
| `integration/` | 실제 Envoy, Kratos, Hydra로 확인하는 통합 테스트 |
| `docs/` | 문서. `docs/_generated/`의 표는 코드에서 생성합니다 |
| `.github/` | CI, 취약점 검사와 코드 분석, 이미지 게시, 문서 배포, 의존성 자동 갱신 |

## 디렉터리별 내용

??? abstract "cmd/ | 실행 파일과 생성 명령"

    `policy`는 서비스의 실행 파일이며 ext_proc gRPC 서버, 인가 서비스(`consent`), `hook-client`, 설정 생성(`config`)을 하위 명령으로 실행합니다. 나머지는 저장소에 두는 파일을 생성하는 명령입니다. `envoyconfig`는 기본 Envoy 설정(`deploy/envoy.json`)을, `docgen`은 문서의 표(`docs/_generated/`)를, `apispec`은 타입 생성에 쓰는 Kratos, Hydra API 명세를 만듭니다. `docgen`의 표 생성 코드는 문서 영역별 안쪽 패키지에 있습니다. `policy`의 안쪽 `database`는 config가 Kratos, Hydra의 DSN을 만드는 환경 변수를 검사합니다.

    {% include-markdown "../_generated/packages.md" start="<!-- packages:cmd:start -->" end="<!-- packages:cmd:end -->" %}

???+ abstract "internal/ | 서비스의 코드"

    서비스가 하는 일을 맡은 패키지 넷(`policy`, `consent`, `extproc`, `clientid`)과 공용 패키지 묶음으로 나뉩니다.

    ??? note "policy | 요청 검사 규칙"

        Kratos로 가는 요청을 넘길지, 거절할지, 본문을 바꿔 넘길지 정합니다. Envoy와 외부 호출을 알지 못하며, 필요한 것은 인터페이스로 받습니다. 검사 단계의 순서는 `check.go`의 `CheckSteps`에, 단계별 규칙은 `steps_*.go`에 있습니다. 안쪽의 `submission`은 제출 본문을 `method`의 정의대로 읽고 다시 만들고, `inspect`는 규칙이 보는 경로와 쿼리 문자열, 제출의 식별자, whoami 세션의 값을 읽습니다.

        {% include-markdown "../_generated/packages.md" start="<!-- packages:internal/policy:start -->" end="<!-- packages:internal/policy:end -->" %}

    ??? note "consent | 인가 서비스"

        Hydra가 로그인 뒤 브라우저를 보내는 인가 요청을 처리하고, 토큰에 넣을 클레임을 만듭니다. 요청 읽기는 `handler.go`, 인가 요청의 판정은 `service.go`, 로그아웃 요청의 판정은 `logout.go`, 주고받는 값은 `dto.go`에 있습니다. 안쪽의 `hydra`, `kratosadmin`은 Hydra와 Kratos의 관리 API를 호출합니다. 안쪽의 `urlclient`는 `client_id`가 `https://` 주소인 클라이언트의 인가 요청에서 인가 화면이 보여 줄 값과 수락할 때 줄 scope, 세션이 최근 2단계 인증을 마쳤는지를 정하며, `clientid`의 `oauthflow`, `clientconfig`를 씁니다. 안쪽의 `approvals`는 사용자가 승인한 클라이언트의 목록과 철회 요청(`/consent/approvals`)을 처리하고, `accessrecord`는 승인과 철회마다 계정 접근 기록 줄을 쓰고, `reply`는 JSON 요청 본문을 읽고 인가 서비스의 JSON 응답과 오류 응답을 씁니다. 안쪽의 `identityclaims`는 Kratos identity로 토큰에 넣을 계정 클레임을 만들고, `refreshhook`은 Hydra의 리프레시 토큰 훅 요청을 읽고 응답합니다.

        {% include-markdown "../_generated/packages.md" start="<!-- packages:internal/consent:start -->" end="<!-- packages:internal/consent:end -->" %}

    ??? note "extproc | Envoy와 주고받는 gRPC 서버"

        Envoy의 ext_proc 메시지를 요청으로 바꿔 `policy`에 묻고, 판정을 Envoy의 응답으로 바꿉니다. `extproctest`는 ext_proc 메시지로 검사 규칙을 확인하는 동작별 테스트입니다. `hooktoken`은 Envoy 훅 리스너의 ext_proc 호출에 답하는 `hook-client`이며, 훅 요청이 올 때 Hydra에서 훅 클라이언트의 액세스 토큰을 받아 `Authorization`에 넣습니다. 파일별 내용과 테스트는 [`hook-client`](hook-client.md)에 있습니다.

        {% include-markdown "../_generated/packages.md" start="<!-- packages:internal/extproc:start -->" end="<!-- packages:internal/extproc:end -->" %}

    ??? note "clientid | URL client_id의 Client ID Metadata Document"

        URL 모양의 `client_id`가 가리키는 Client ID Metadata Document를 Envoy의 클라이언트 정보 리스너로 가져오고(`fetcher.go`, `listener.go`), 문서의 필드를 확인해 클라이언트로 읽습니다(`metadata.go`). 문서와 키에 연결하는 Smokescreen의 설정 파일은 `smokescreen`이 만들고 policy 이미지의 `config`가 씁니다. `CLIENT_ID_METADATA_RESOLVER`를 설정하면 `smokescreen`이 Smokescreen의 DNS 질의를 받아 안쪽 `doh`로 Envoy의 DNS over HTTPS 리스너에 넘깁니다. 안쪽의 `urlshape`는 `client_id`가 문서를 가져올 수 있는 주소 모양인지와 문서의 redirect URI가 받는 모양인지 확인합니다. Smokescreen이 연결하지 않는 대역의 목록은 `smokescreen`의 `ranges.go`에 있습니다. 1분 동안 새로 가져오는 문서 수는 등록 가능 도메인마다, 그리고 모두 합쳐 안쪽 `cache`의 `Limit`으로 셉니다.

        `oauthflow`는 `client_id`가 `https://` 주소인 인가 요청과 토큰 요청을 Hydra로 넘기기 전에 다룹니다. 문서와 같은 클라이언트를 Hydra 관리 API로 만들거나 바꾸며(안쪽의 `hydraclient`), 읽은 문서를 정한 시간 동안 기억합니다(안쪽의 `cache`). 문서를 정한 기간 안에 다시 읽지 못한 클라이언트는 지웁니다(`expiry.go`). 안쪽의 `tokenrequest`는 토큰 요청에서 Hydra가 인증할 클라이언트의 id를 읽습니다. `extproc`가 `CLIENT_ID_METADATA_ENABLED`를 켰을 때 부릅니다.

        `tempclaudecoderedirect`는 문서에 포트 없이 적은 `localhost` redirect URI를 인가 요청의 포트와 상관없이 받게 합니다. Hydra에 등록할 주소를 더하고, 인가 요청과 토큰 요청의 `redirect_uri`를 `127.0.0.1` 표기로 바꾸고, 인가 응답을 `localhost` 표기로 되돌립니다. 지원 중단으로 표시한 패키지입니다([지원 중단 패키지의 호출](checks.md#지원-중단-패키지의-호출)).

        `tempchatgptappauth`는 ChatGPT의 앱별 클라이언트(`https://chatgpt.com/oauth/<앱>/client.json`)를 토큰 요청의 인증 없이(`none`) 등록하게 합니다. `oauthflow`가 문서를 읽은 뒤 부릅니다. 지원 중단으로 표시한 패키지입니다([지원 중단 패키지의 호출](checks.md#지원-중단-패키지의-호출)).

        `clientconfig`는 믿는 클라이언트 목록, 읽기·쓰기·선택 scope, 지정할 수 있는 resource 설정(`CLIENT_ID_METADATA_TRUSTED_CLIENTS`, `CLIENT_ID_METADATA_READ_SCOPE`, `CLIENT_ID_METADATA_WRITE_SCOPE`, `CLIENT_ID_METADATA_OPT_IN_SCOPES`, `CLIENT_ID_METADATA_RESOURCES`)을 읽습니다. `oauthflow`, `extproc`, policy 이미지의 `config`가 씁니다.

        `clientidtest`는 테스트가 루프백 주소의 문서 서버에서 문서를 가져오게 하는 클라이언트 정보 리스너 자리와 DNS over HTTPS 서버의 처리기이며 테스트에서만 씁니다.

        {% include-markdown "../_generated/packages.md" start="<!-- packages:internal/clientid:start -->" end="<!-- packages:internal/clientid:end -->" %}

    ??? note "ory/ | Kratos, Hydra와 주고받는 값"

        `kratosapi`와 `hydraapi`는 OpenAPI 명세에서 생성한 API 타입이고, `whoami`는 Kratos 공개 API로 세션을 조회합니다. `hydranames`는 Hydra가 표준과 다른 이름으로 받거나 내보내는 값을 표준 이름에 맞춥니다. Hydra 설정으로 맞출 수 있는 이름은 `config/hydraconfig`에 두고, 여기에는 설정으로 맞출 수 없는 것만 둡니다.

        {% include-markdown "../_generated/packages.md" start="<!-- packages:internal/ory:start -->" end="<!-- packages:internal/ory:end -->" %}

    ??? note "adapter/ | 외부 호출"

        외부 서비스를 호출하는 일만 합니다. 언제 호출할지는 `policy`가 정합니다.

        {% include-markdown "../_generated/packages.md" start="<!-- packages:internal/adapter:start -->" end="<!-- packages:internal/adapter:end -->" %}

    ??? note "config/ | 설정 값과 설정 파일 생성"

        환경 변수의 이름과 기본값(`envvar`), 주소와 포트 같은 고정 값(`layout`)을 두고, Envoy 설정과 Kratos, Hydra 추가 설정을 생성합니다. `envoyconfig`는 설정 값을 읽어 전체를 조립하고 훅 리스너, 상태 확인용 내부 리스너, 훅 클라이언트 파일을 만들며, 필터, 경로, 프록시 대상, 관리 리스너, 외부로 전달하는 리스너, 접근 로그는 안쪽 패키지가 만듭니다. `operatorenv`는 운영자 설정 파일(`kratos.env`, `hydra.env`)을 검사합니다.

        {% include-markdown "../_generated/packages.md" start="<!-- packages:internal/config:start -->" end="<!-- packages:internal/config:end -->" %}

    ??? note "apierror | 거절 응답의 형식과 목록"

        policy 서비스와 인가 서비스가 반환하는 오류 응답을 한 곳에서 정의합니다.

        {% include-markdown "../_generated/packages.md" start="<!-- packages:internal/apierror:start -->" end="<!-- packages:internal/apierror:end -->" %}

??? abstract "tools/ | 저장소를 검사하는 도구"

    `structcheck`는 [소스 구조](checks.md#소스-구조) 규칙을, `screenstest`는 `examples/screens/`의 예시 화면이 보내는 필드와 경로가 저장소의 정의와 맞는지를 `go test`로 확인합니다.

    {% include-markdown "../_generated/packages.md" start="<!-- packages:tools:start -->" end="<!-- packages:tools:end -->" %}

??? abstract "deploy/ | 배포 파일"

    | 파일 | 내용 |
    | --- | --- |
    | `compose.yaml` | Compose의 컨테이너 구성 |
    | `kustomization.yaml` | Kubernetes 구성. 운영자 설정 파일을 읽어 Secret과 ConfigMap을 만듭니다 |
    | `kubernetes/` | Kubernetes 매니페스트와 선택 구성(`admin`, `cleanup`) |
    | `env.example` | 설정 항목 |
    | `envoy.json` | 기본 Envoy 설정(생성 파일) |
    | `kratos/` | Kratos 설정, identity schema, 운영자 설정 파일의 예시(`kratos.env.example`) |
    | `hydra/` | Hydra 설정, 운영자 설정 파일의 예시(`hydra.env.example`) |

??? abstract "integration/ | 통합 테스트"

    실제 Envoy, Kratos, Hydra를 띄워 확인합니다. 파일은 동작별로 나뉘며 도우미는 `*_helpers_test.go`에 있습니다. 실행 방법은 [검사 실행](checks.md#통합-테스트)에 있습니다.

??? abstract "docs/ | 문서"

    | 디렉터리 | 내용 |
    | --- | --- |
    | `start/` | 설치, 버전 갱신 |
    | `flow/` | 요청 경로, 로그인, 검사 순서 |
    | `integrate/` | 클라이언트 앱, 로그인 화면, 애플리케이션 서버 연동 |
    | `features/` | 기능별 설정과 동작 |
    | `reference/` | 환경 변수, 제출 본문, 응답, 로그, 설정 파일 |
    | `contribute/` | 기여 가이드 |
    | `_generated/` | 표(생성 파일) |

각 프로세스의 역할과 요청 처리 과정은 [요청 경로](../flow/request.md)를 참고하세요. 파일 길이와 `dto.go` 같은 구조 규칙은 [소스 구조](checks.md#소스-구조)에 있습니다.
