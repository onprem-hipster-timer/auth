# 인가 화면

<img src="../../../assets/screens/consent.png" alt="클라이언트 이름에 로그인한다는 제목과 클라이언트가 할 수 있는 일의 목록, 계속하기와 취소 버튼이 있는 인가 화면" class="screen">

## 목적

클라이언트가 사용자의 계정으로 토큰을 받아도 되는지 사용자에게 묻고, 결정을 인가 서비스에 전달합니다([인가](../../features/consent.md)).

## 진입

| 진입 경로 | 주소에 붙는 값 |
| --- | --- |
| 인가 서비스가 인가 화면이 필요한 클라이언트의 인가 요청에서 보냄 | `consent_challenge` |
| 인가 서비스가 URL `client_id` 클라이언트의 로그아웃 요청에서 보냄([로그아웃 확인](#로그아웃-확인)) | `logout_challenge` |

## 화면 요소

| 요소 | 요구 사항 |
| --- | --- |
| 클라이언트 이름 | 응답의 `client_name`. 없으면 `client_id` |
| 허용하면 클라이언트가 받는 것 | 계정의 이메일 주소와 이름, 그리고 `requested_scope`의 scope별 설명. 설명을 정하지 않은 scope는 이름을 그대로 표시 |
| 허용 버튼 | `accept: true`로 제출 |
| 거부 버튼 | `accept: false`로 제출 |
| 알림 영역 | 오류를 표시 |

### URL client_id 클라이언트

<img src="../../../assets/screens/consent-client-id-metadata.png" alt="client_id 호스트에 로그인한다는 제목과 확인되지 않은 앱, 이 기기의 앱, 최근 등록된 도메인 안내, 할 수 있는 일의 목록, 꺼져 있는 쓰기 권한 선택, 이동할 주소, 계속하기와 취소 버튼이 있는 인가 화면" class="screen">

응답에 `client_id_metadata`가 있으면 `client_id`가 `https://` 주소인 클라이언트입니다([URL client_id 클라이언트의 값](../../features/consent.md#url-client_id-클라이언트의-값)). 위 표 대신 다음 요소를 표시합니다.

| 요소 | 요구 사항 |
| --- | --- |
| 클라이언트 이름 | `trusted`가 `true`이면 `client_name`, 아니면 `client_id_host` |
| 확인되지 않은 앱 안내 | `trusted`가 `false`일 때. `declared_name`이 있으면 앱이 밝힌 이름으로 함께 표시 |
| 이 기기의 앱 안내 | `loopback_redirect`가 `true`일 때 |
| 최근 등록된 도메인 안내 | `new_domain`이 `yes`일 때 |
| 허용하면 클라이언트가 받는 것 | `read_requested`가 `true`이면 읽기 권한, `requested_scope`에 `offline_access`가 있으면 로그인 상태 유지. 이 클라이언트의 토큰에는 계정의 이메일 주소와 이름이 없으므로 표시하지 않음 |
| 쓰기 권한 선택 | `write_requested`가 `true`일 때. 처음에는 꺼져 있고, 켠 상태를 `write`로 제출 |
| 선택 권한 선택 | `opt_in_requested`의 scope마다 하나. 처음에는 꺼져 있고, 켠 scope의 이름을 목록으로 모아 `opt_in`으로 제출 |
| 이동할 주소 | `redirect_host`. 언제나 표시 |
| 허용 버튼 | `accept: true`와 `write`, `opt_in`으로 제출. `read_requested`가 `false`이면 쓰기 권한이나 선택 권한을 하나 이상 켰을 때만 누를 수 있음 |
| 거부 버튼 | `accept: false`로 제출 |

이 클라이언트가 요청할 수 있는 scope는 읽기, 쓰기, 선택 scope와 `openid`, `offline_access`, `offline`뿐입니다([요청할 수 있는 scope](../../features/client-id-metadata.md#요청할-수-있는-scope)). 읽기와 쓰기의 scope 이름은 운영자가 정하므로 화면은 `read_requested`, `write_requested`로 판단합니다. 클라이언트가 `offline`을 요청해도 `requested_scope`에는 `offline_access`로 옵니다.

선택 scope는 `opt_in_requested`에 이름으로만 옵니다. 선택 권한의 설명은 화면이 scope 이름마다 정하고, 설명을 정하지 않은 scope는 이름을 그대로 표시합니다.

## 처리 순서

1. 주소의 `consent_challenge`로 인가 요청의 내용을 읽습니다.
2. 클라이언트 이름과 허용하면 클라이언트가 받는 것을 표시합니다.
3. 사용자의 결정을 제출합니다.
4. 응답의 `redirect_to`로 이동합니다.

## 인터페이스

| 용도 | 요청 |
| --- | --- |
| 인가 요청 읽기 | `GET /consent/request?consent_challenge=<값>` |
| 결정 제출 | `POST /consent` `{"consent_challenge":"<값>","accept":true,"write":false,"opt_in":[]}` |

## 응답 처리

모든 화면에 공통인 응답은 [공통 요구 사항](common.md#응답-처리)을 따릅니다.

| 응답 | 의미 | 처리 |
| --- | --- | --- |
| `GET /consent/request` 200 | 인가 요청의 내용(`client_id`, `client_name`, `requested_scope`, `requested_access_token_audience`, URL `client_id` 클라이언트이면 `client_id_metadata`) | 표시합니다 |
| `POST /consent` 200 | 결정이 전달됨 | `redirect_to`로 이동합니다 |
| 403 `consent_forbidden` | 세션이 없거나 인가 요청의 사용자와 다른 계정 | 클라이언트에서 로그인을 다시 시작하게 합니다 |
| 403 `second_factor_required` | URL `client_id` 클라이언트인데 2단계 인증을 거치지 않은 회원의 세션 | 2단계 인증을 받고 돌아오게 합니다([2단계 인증 요구](#2단계-인증-요구)) |
| `invalid_consent_challenge` | 인가 요청이 없거나 만료됨 | 클라이언트에서 로그인을 다시 시작하게 합니다 |

### 2단계 인증 요구

`second_factor_required`를 받아도 인가 요청은 남아 있습니다. 화면은 다음 순서로 2단계 인증을 받은 뒤 같은 주소로 돌아와 처리 순서를 처음부터 다시 합니다.

1. `GET /identity/self-service/login/browser?refresh=true&aal=aal2&return_to=<지금 화면 주소>`로 로그인 플로우를 만듭니다. 지금 화면 주소는 `consent_challenge`를 담은 그대로입니다.
2. 플로우에 `totp`나 `lookup_secret` 그룹이 있으면 2단계 인증을 받습니다. 마치면 Kratos가 `return_to`로 보냅니다.
3. 두 그룹이 모두 없으면 2단계 인증을 등록하지 않은 회원입니다. 설정 화면에서 TOTP나 복구 코드를 등록하게 하고, 등록을 마치면 지금 화면 주소로 돌아옵니다. 등록한 세션은 2단계 인증을 거친 세션입니다.

사용자가 2단계 인증 대신 거부를 고르면 `accept: false`로 제출합니다. 거부는 2단계 인증 없이도 받습니다.

게스트는 `second_factor_required`를 받지 않습니다. 인가 서비스가 인가 요청을 거부하므로, 결정 제출은 다른 거부와 같이 200 `redirect_to`로, 인가 요청 읽기는 `invalid_consent_challenge`로 답합니다.

`return_to`로 쓸 인가 화면 주소는 Kratos의 `selfservice.allowed_return_urls`에 있어야 합니다([운영자가 정할 설정](../../features/second-factor.md#운영자가-정할-설정)).

## 로그아웃 확인

주소에 `logout_challenge`가 있으면 URL `client_id` 클라이언트가 시작한 로그아웃을 사용자에게 확인합니다([로그아웃 확인](../../features/consent.md#로그아웃-확인)).

| 요소 | 요구 사항 |
| --- | --- |
| 클라이언트 이름 | `trusted`가 `true`이면 `client_name`, 아니면 `client_id_host` |
| 확인되지 않은 앱 안내 | `trusted`가 `false`일 때. `declared_name`이 있으면 앱이 밝힌 이름으로 함께 표시 |
| 끝나는 로그인 | 허용하면 이 브라우저의 로그인이 끝난다는 안내 |
| 허용 버튼 | `accept: true`로 제출 |
| 거부 버튼 | `accept: false`로 제출 |
| 알림 영역 | 오류와 결과를 표시 |

| 용도 | 요청 |
| --- | --- |
| 로그아웃 요청 읽기 | `GET /consent/logout/request?logout_challenge=<값>` |
| 결정 제출 | `POST /consent/logout` `{"logout_challenge":"<값>","accept":true}` |

| 응답 | 의미 | 처리 |
| --- | --- | --- |
| `GET /consent/logout/request` 200 | 로그아웃 요청의 내용(`client_id`, `client_name`, `client_id_metadata`) | 표시합니다 |
| `POST /consent/logout` 200 | 허용이 전달됨 | `redirect_to`로 이동합니다 |
| `POST /consent/logout` 204 | 거부가 전달됨 | 로그인을 유지했다고 알립니다. 이동할 주소가 없습니다 |
| 403 `consent_forbidden` | 세션이 없거나 로그아웃 요청의 사용자와 다른 계정 | 로그아웃할 수 없다고 알립니다 |
| `invalid_logout_challenge` | 로그아웃 요청이 없거나 이미 처리됨 | 클라이언트에서 로그아웃을 다시 시작하게 합니다 |

예시 화면(`examples/screens/consent.html`)은 `consent_challenge`만 처리합니다.

## 화면 전환

| 조건 | 이동 |
| --- | --- |
| 인가의 허용 또는 거부 | `redirect_to`(Hydra). 클라이언트의 `redirect_uri`로 이어집니다 |
| 로그아웃의 허용 | `redirect_to`(Hydra). 클라이언트가 보낸 `post_logout_redirect_uri`로 이어지고, 보내지 않았으면 `AUTH_PUBLIC_URL` 뒤에 `/`를 붙인 주소로 이어집니다 |
| 로그아웃의 거부 | 없음 |

## 세션

모든 요청에 로그인 화면에서 만든 Kratos 세션 쿠키가 필요합니다. `csrf_token`은 사용하지 않습니다.

클라이언트는 요청한 scope와 관계없이 토큰에서 계정의 이메일 주소와 이름을 받습니다. `client_id`가 `https://` 주소인 클라이언트는 받지 않습니다([토큰 클레임](../../features/clients.md#토큰-클레임)).

```js
{% include "../../../examples/screens/consent.js" start="// docs:consent:start" end="// docs:consent:end" %}
```

## 보안

!!! warning "클라이언트 이름"
    `client_name`은 클라이언트를 등록한 쪽이 정한 문자열입니다. 텍스트로 표시하며, 화면의 다른 문구와 구분되게 보입니다.

!!! warning "앱이 밝힌 이름"
    `declared_name`은 클라이언트가 문서에 적은 문자열입니다. 클라이언트 이름 자리에 쓰지 않고, 확인되지 않은 앱 안내와 함께 앱이 밝힌 이름으로만 표시합니다.

!!! warning "쓰기 권한"
    쓰기 권한 선택은 꺼진 상태로 시작합니다. 사용자가 켰을 때만 `write: true`를 제출합니다.

    선택 권한 선택도 꺼진 상태로 시작합니다. 사용자가 켠 scope만 `opt_in`에 담습니다.

!!! warning "요청한 scope"
    `requested_scope`의 scope를 모두 표시합니다. 설명을 정하지 않은 scope도 숨기지 않고 이름을 그대로 표시합니다.

!!! warning "결정"
    허용과 거부를 모두 제공하고, 사용자가 버튼을 누르기 전에는 결정을 제출하지 않습니다. 화면을 여는 것만으로 허용되지 않아야 합니다.

??? note "계정 확인"
    인가 서비스는 요청의 세션이 인가 요청의 사용자와 같은 계정인지 확인하고, 다르면 403 `consent_forbidden`으로 응답합니다. 화면은 계정을 직접 비교하지 않습니다.

??? note "프레임"
    인가 화면은 버튼 한 번으로 결정이 전달되므로 [프레임 요구 사항](common.md#보안)을 반드시 적용합니다.

## 참조

| 자료 | 다루는 내용 |
| --- | --- |
| [Custom login and consent flow](https://www.ory.com/docs/oauth2-oidc/custom-login-consent/flow) | 인가 요청의 조회, 수락, 거부, 화면 없는 수락 |
| [OpenID Connect Core 1.0](https://openid.net/specs/openid-connect-core-1_0.html) §3.1.2.4, §11 | 인가에서 사용자에게 알릴 것, `offline_access`의 인가 |
| [OWASP ASVS 5.0.0](https://github.com/OWASP/ASVS/tree/v5.0.0_release/5.0/en) V10.7 | 인가 관리 |
| [RFC 9700](https://www.rfc-editor.org/rfc/rfc9700) §4.16 | 프레임 방지 |
