# 저장소 구조

## 한눈에 보기

실행 파일이 두 서비스를 조립하고, 두 서비스는 공용 패키지를 사용합니다. 화살표는 import 방향입니다.

```mermaid
flowchart TD
    cmd(["cmd/policy<br/>실행 파일"])

    subgraph check["요청 검사"]
        direction TB
        extproc["extproc<br/>Envoy와 주고받는 gRPC"]
        policy["policy<br/>검사 규칙"]
        submission["submission<br/>제출 본문 읽기"]
        extproc --> policy --> submission
    end

    subgraph approve["클라이언트 승인"]
        direction TB
        consent["consent<br/>승인 서비스"]
        admin["hydra, kratosadmin<br/>관리 API 호출"]
        consent --> admin
    end

    subgraph shared["공용 패키지"]
        direction LR
        apierror["apierror<br/>거절 응답 목록"]
        ory["ory/<br/>Kratos, Hydra 타입과 세션 조회"]
        adapter["adapter/<br/>외부 호출과 기록"]
        config["config/<br/>설정 값"]
    end

    cmd --> check
    cmd --> approve
    check --> shared
    approve --> shared

    classDef entry fill:#00695c,stroke:#004d40,color:#ffffff
    classDef service fill:#e0f2f1,stroke:#00897b,color:#004d40
    classDef inner fill:#ffffff,stroke:#00897b,stroke-dasharray:4 3,color:#004d40
    classDef common fill:#eceff1,stroke:#78909c,color:#263238
    class cmd entry
    class extproc,policy,consent service
    class submission,admin inner
    class apierror,ory,adapter,config common
    style check fill:#f4fbfa,stroke:#b2dfdb,color:#004d40
    style approve fill:#f4fbfa,stroke:#b2dfdb,color:#004d40
    style shared fill:#fafafa,stroke:#cfd8dc,color:#37474f
```

| 표시 | 뜻 |
| --- | --- |
| 진한 상자 | 실행 파일 |
| 채운 상자 | 서비스가 하는 일을 맡은 패키지 |
| 점선 상자 | 한 패키지만 쓰는 패키지(그 패키지의 `internal/` 아래) |
| 회색 상자 | 공용 패키지 |

공용 패키지를 사용하는 쪽은 다음과 같습니다.

| 사용하는 쪽 | `apierror` | `ory/` | `adapter/` | `config/` |
| --- | :---: | :---: | :---: | :---: |
| `extproc` | | | ● | ● |
| `policy` | ● | ● | | ● |
| `consent` | ● | ● | ● | ● |
| `cmd/policy` | | ● | | ● |

`ory/whoami`는 `adapter/outbound`의 HTTP 클라이언트를 사용합니다.

## 최상위 디렉터리

| 디렉터리 | 내용 |
| --- | --- |
| `cmd/` | 실행 파일과 생성 명령 |
| `internal/` | 서비스의 코드 |
| `deploy/` | 배포 파일(Compose, Kratos와 Hydra 설정, 생성된 Envoy 설정) |
| `integration/` | 실제 Envoy, Kratos, Hydra로 확인하는 통합 테스트 |
| `docs/` | 문서. `docs/_generated/`의 표는 코드에서 생성합니다 |
| `.github/` | CI, 의존성 자동 갱신 |

## 디렉터리별 내용

항목을 펼치면 그 안의 패키지와 파일을 볼 수 있습니다.

??? abstract "cmd/ | 실행 파일과 생성 명령"

    | 명령 | 하는 일 |
    | --- | --- |
    | `policy` | policy 서비스 실행 파일. ext_proc gRPC 서버, 승인 서비스(`consent`), 설정 생성(`config`)을 하위 명령으로 실행합니다 |
    | `envoyconfig` | 기본 Envoy 설정(`deploy/envoy.json`)을 생성합니다 |
    | `docgen` | 문서에 들어가는 표(`docs/_generated/`)를 생성합니다 |
    | `apispec` | Kratos, Hydra OpenAPI 명세를 타입 생성에 쓰는 형태로 변환합니다 |

???+ abstract "internal/ | 서비스의 코드"

    서비스가 하는 일을 맡은 패키지 셋과 공용 패키지 묶음으로 나뉩니다.

    ??? note "policy | 요청 검사 규칙"

        Kratos로 가는 요청을 넘길지, 거절할지, 본문을 바꿔 넘길지 정합니다. Envoy와 외부 호출을 알지 못하며, 필요한 것은 인터페이스로 받습니다.

        | 파일 | 내용 |
        | --- | --- |
        | `check.go` | 검사 단계의 순서(`CheckSteps`) |
        | `steps_*.go` | 단계별 규칙 |
        | `dto.go` | 요청, 거절 응답 등 주고받는 값 |
        | `internal/submission/` | 제출 본문을 `method`의 정의대로 읽고 다시 만듭니다. `policy`만 사용합니다 |

    ??? note "consent | 승인 서비스"

        Hydra가 로그인 뒤 브라우저를 보내는 클라이언트 승인 요청을 처리하고, 토큰에 넣을 클레임을 만듭니다.

        | 파일 | 내용 |
        | --- | --- |
        | `handler.go` | 경로 연결, 요청 읽기 |
        | `service.go` | 수락, 거부, 토큰 갱신 허용의 판정 |
        | `dto.go` | 요청과 응답의 값 |
        | `claims.go` | 토큰 클레임 |
        | `internal/hydra/` | Hydra 관리 API의 승인 요청 조회, 수락, 거부 |
        | `internal/kratosadmin/` | Kratos 관리 API의 identity 조회 |

    ??? note "extproc | Envoy와 주고받는 gRPC 서버"

        Envoy의 ext_proc 메시지를 요청으로 바꿔 `policy`에 묻고, 판정을 Envoy의 응답으로 바꿉니다. 응답 뒤의 메일 제출 훅 호출과 접근 기록도 여기서 실행합니다.

        | 위치 | 내용 |
        | --- | --- |
        | `server.go` | 스트림 처리 |
        | `env.go` | 환경 변수로 서버 조립 |
        | `extproctest/` | ext_proc 메시지로 검사 규칙을 확인하는 동작별 테스트 |

    ??? note "ory/ | Kratos, Hydra와 주고받는 값"

        | 패키지 | 내용 |
        | --- | --- |
        | `kratosapi` | Kratos API 타입. OpenAPI 명세에서 생성합니다 |
        | `hydraapi` | Hydra API 타입. OpenAPI 명세에서 생성합니다 |
        | `whoami` | Kratos 공개 API의 세션 조회 |

    ??? note "adapter/ | 외부 호출과 기록"

        호출하고 기록하는 일만 합니다. 언제 호출할지, 무엇을 기록할지는 `policy`가 정합니다.

        | 패키지 | 내용 |
        | --- | --- |
        | `ratelimit` | 요청 제한 집계 저장소 |
        | `turnstile` | Turnstile 토큰 확인 |
        | `mailhook` | 메일 제출 훅 호출 |
        | `accesslog` | 접근 기록 쓰기 |
        | `outbound` | 외부 호출에 쓰는 HTTP 클라이언트 |

    ??? note "config/ | 설정 값과 설정 파일 생성"

        | 패키지 | 내용 |
        | --- | --- |
        | `envvar` | 환경 변수의 이름, 기본값, 설명 |
        | `layout` | 주소, 포트, 경로, Envoy 제한 값 |
        | `envoyconfig` | Envoy 설정 생성 |
        | `kratosconfig` | Kratos 추가 설정 생성 |
        | `hydraconfig` | Hydra 추가 설정 생성 |
        | `operatorenv` | 운영자 설정 파일(`kratos.env`, `hydra.env`) 검사 |

    ??? note "apierror, structcheck"

        | 패키지 | 내용 |
        | --- | --- |
        | `apierror` | 거절 응답의 형식과 목록 |
        | `structcheck` | [소스 구조](checks.md#소스-구조) 규칙을 확인하는 테스트 |

??? abstract "deploy/ | 배포 파일"

    | 파일 | 내용 |
    | --- | --- |
    | `compose.yaml` | 컨테이너 구성 |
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
