# 연결된 앱 화면

## 목적

사용자가 승인한 클라이언트를 보여 주고, 사용자가 고른 클라이언트의 승인을 철회합니다([승인한 클라이언트](../../features/consent.md#승인한-클라이언트)).

## 진입

| 진입 경로 | 주소에 붙는 값 |
| --- | --- |
| 로그인 사이트의 메뉴나 링크 | 없음 |

Kratos와 Hydra가 브라우저를 보내는 화면이 아니므로 설정 항목이 없습니다. 로그인 화면과 같은 출처에 둡니다([공통 요구 사항](common.md#화면의-주소)).

## 화면 요소

| 요소 | 요구 사항 |
| --- | --- |
| 클라이언트 이름 | 항목의 `client_name`. 없으면 `client_id` |
| 받은 권한 | `granted_scope`의 scope별 설명. 설명을 정하지 않은 scope는 이름을 그대로 표시 |
| 승인한 시각 | `handled_at` |
| 철회 버튼 | 항목마다 하나. 누르면 그 항목의 `client_id`로 철회 요청 |
| 빈 목록 안내 | `approvals`가 비었을 때 |
| 알림 영역 | 오류를 표시 |

### URL client_id 클라이언트

항목에 `client_id_metadata`가 있으면 `client_id`가 `https://` 주소인 클라이언트입니다. 인가 화면과 같은 규칙으로 표시합니다([인가 화면](consent.md#url-client_id-클라이언트)).

| 요소 | 요구 사항 |
| --- | --- |
| 클라이언트 이름 | `trusted`가 `true`이면 `client_name`, 아니면 `client_id_host` |
| 확인되지 않은 앱 안내 | `trusted`가 `false`일 때. `declared_name`이 있으면 앱이 밝힌 이름으로 함께 표시 |
| 받은 권한 | `read_granted`가 `true`이면 읽기 권한, `write_granted`가 `true`이면 쓰기 권한, `opt_in_granted`의 scope마다 그 선택 권한, `granted_scope`에 `offline_access`가 있으면 로그인 상태 유지. `offline`으로 받은 승인도 `offline_access`로 옵니다 |

## 처리 순서

1. 목록을 읽어 표시합니다.
2. 사용자가 철회 버튼을 누르면 확인을 받은 뒤 철회를 요청합니다.
3. 철회가 끝나면 목록을 다시 읽습니다.

## 인터페이스

| 용도 | 요청 |
| --- | --- |
| 목록 읽기 | `GET /consent/approvals` |
| 철회 | `DELETE /consent/approvals` `{"client_id":"<값>"}` |

## 응답 처리

모든 화면에 공통인 응답은 [공통 요구 사항](common.md#응답-처리)을 따릅니다.

| 응답 | 의미 | 처리 |
| --- | --- | --- |
| `GET /consent/approvals` 200 | 승인한 클라이언트 목록 | 표시합니다 |
| `DELETE /consent/approvals` 204 | 철회됨 | 목록을 다시 읽습니다 |
| 403 `consent_forbidden` | 세션이 없거나 2단계 인증을 마치지 않은 세션 | 로그인 화면으로 보냅니다 |

## 세션

두 요청 모두 로그인 화면에서 만든 Kratos 세션 쿠키가 필요합니다. `csrf_token`은 사용하지 않습니다.

## 보안

!!! warning "클라이언트 이름"
    `client_name`과 `declared_name`은 클라이언트가 정한 문자열입니다. 텍스트로 표시하며, `declared_name`은 클라이언트 이름 자리에 쓰지 않습니다.

!!! warning "철회 확인"
    철회는 되돌릴 수 없습니다. 사용자가 확인하기 전에는 요청하지 않습니다.

!!! warning "남는 액세스 토큰"
    철회한 뒤에도 이미 발급한 액세스 토큰은 만료될 때까지 서명 확인을 통과합니다([철회](../../features/consent.md#철회)). 화면은 철회가 바로 모든 접근을 끊는다고 안내하지 않습니다.

??? note "프레임"
    철회는 버튼 한 번으로 요청되므로 [프레임 요구 사항](common.md#보안)을 적용합니다.

## 참조

| 자료 | 다루는 내용 |
| --- | --- |
| [Hydra 관리 API](https://www.ory.com/docs/hydra/reference/api) | 인가 세션의 조회(`listOAuth2ConsentSessions`)와 철회(`revokeOAuth2ConsentSessions`) |
| [OWASP ASVS 5.0.0](https://github.com/OWASP/ASVS/tree/v5.0.0_release/5.0/en) V10.7 | 인가 관리 |
