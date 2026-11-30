# 클라이언트 승인

클라이언트 승인은 사용자의 계정으로 클라이언트가 토큰을 받아도 되는지 정하는 단계입니다(Hydra의 consent). 주소와 설정 이름에는 Hydra의 용어인 `consent`가 그대로 쓰입니다.

로그인이 끝나면 Hydra는 브라우저를 `/consent`로 보냅니다. 승인 서비스는 이 요청을 받아 클라이언트에 줄 scope와 audience를 확정하고, 토큰에 넣을 계정 클레임을 Kratos의 계정 정보로 정합니다.

```mermaid
flowchart TD
    start(["GET /consent?consent_challenge=..."]) --> skip{"화면 없이<br/>수락할 수 있는 요청"}
    skip -- "예" --> account{"계정이 있고<br/>active"}
    skip -- "아니요" --> ui{"CONSENT_UI_URL 설정"}
    ui -- "예" --> screen["승인 화면으로 이동"]
    ui -- "아니요" --> reject["거부(access_denied)"]
    screen -- "POST /consent" --> decide{"accept"}
    decide -- "true" --> account
    decide -- "false" --> reject
    account -- "예" --> accept["수락"]
    account -- "아니요" --> reject
    accept --> done(["Hydra로 이동"])
    reject --> done
```

## 화면 없는 수락

다음 요청은 승인 화면 없이 수락합니다. 요청한 scope와 audience를 모두 허용합니다.

- `--skip-consent`로 등록한 클라이언트의 요청([클라이언트 등록](clients.md#클라이언트-등록))
- Hydra가 승인 화면을 생략할 수 있다고 판단한 요청(승인 요청의 `skip`이 `true`)

## 승인 화면

그 밖의 클라이언트는 사용자의 승인이 필요합니다. `CONSENT_UI_URL`을 설정하면 승인 서비스가 브라우저를 그 주소로 보내며, 주소에 `consent_challenge`가 붙습니다. 설정하지 않으면 이런 클라이언트의 인가 요청은 `access_denied`로 거부됩니다.

승인 화면은 운영자가 만드는 웹 페이지이며, 다음 두 요청을 사용합니다. 두 요청 모두 로그인한 사용자의 Kratos 세션(쿠키 또는 `X-Session-Token`)이 필요하고, 그 세션의 계정이 승인 요청의 사용자와 같아야 합니다.

| 요청 | 응답 |
| --- | --- |
| `GET /consent/request?consent_challenge=<값>` | 200. `client_id`, `client_name`, `requested_scope`, `requested_access_token_audience` |
| `POST /consent` (JSON `{"consent_challenge": "<값>", "accept": true}`) | 200. `{"redirect_to": "<주소>"}`. 승인 화면은 브라우저를 이 주소로 이동시킵니다 |

`accept`가 `false`이면 승인 요청을 거부하며, 클라이언트는 `redirect_uri`에서 `error=access_denied`를 받습니다.

!!! warning "승인 화면의 출처"
    승인 화면은 로그인 화면과 같은 조건을 충족해야 Kratos 세션 쿠키를 보낼 수 있습니다([로그인 화면의 출처](../flow/login.md#로그인-화면의-요청)).

## 계정 확인

승인 서비스는 수락하기 전에 Kratos에서 계정을 조회합니다. 계정이 없거나 비활성화되어 있으면(`state`가 `active`가 아님) 수락하지 않고 거부하며, 클라이언트는 `redirect_uri`에서 `error=access_denied`를 받습니다. 화면 없는 수락과 승인 화면의 수락에 모두 적용됩니다.

비활성화된 계정의 세션은 Kratos가 인정하지 않으므로, 승인 화면의 두 요청은 계정이 비활성화된 뒤에는 403(`consent_forbidden`)으로 응답합니다.

## 토큰 갱신

승인 서비스는 Hydra가 리프레시 토큰을 갱신할 때 호출하는 훅도 처리합니다. 갱신할 때마다 Kratos에서 계정을 조회해 클레임을 다시 정하고, 계정이 없거나 비활성화되어 있으면 갱신을 거부합니다([갱신 시 계정 확인](clients.md#갱신-시-계정-확인)). 이 훅은 네트워크 네임스페이스 안에서만 호출할 수 있으며 Envoy는 전달하지 않습니다.

## 오류 응답

| 상황 | 응답 |
| --- | --- |
| `consent_challenge`가 없음 | 400 `invalid_consent_challenge` |
| Hydra가 승인 요청을 찾지 못함 | Hydra의 상태 코드(알 수 없는 값은 404)와 `invalid_consent_challenge` |
| `POST /consent`의 본문이 JSON이 아니거나 `consent_challenge`, `accept`가 없음 | 400 `invalid_request_body` |
| 세션이 없거나 세션의 계정이 승인 요청의 사용자와 다름 | 403 `consent_forbidden` |
| Hydra나 Kratos에 연결할 수 없거나 제한 시간 초과 | 502 |

승인 서비스가 중단되면 `/healthz`가 503으로 응답합니다([상태 확인](../flow/request.md#상태-확인)).
