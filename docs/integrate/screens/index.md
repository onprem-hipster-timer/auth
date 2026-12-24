# 화면

로그인, 회원 가입, 이메일 인증, 계정 복구, 설정 변경, 오류, 인가 화면은 운영자가 만들어 제공하는 웹 페이지입니다. Kratos와 Hydra가 브라우저를 화면의 주소로 보내고, 화면은 auth에 요청해 사용자의 입력을 처리합니다.

[연결된 앱](approvals.md) 화면은 사용자가 승인한 클라이언트를 보여 주고 승인을 철회하는 페이지입니다. Kratos와 Hydra가 브라우저를 보내지 않으므로 로그인 사이트의 메뉴나 링크로 엽니다.

## 화면 목록

| [로그인](login.md) | [회원 가입](registration.md) | [이메일 인증](verification.md) | [계정 복구](recovery.md) |
| :---: | :---: | :---: | :---: |
| <a href="login/"><img src="../../assets/screens/login.png" alt="이메일과 비밀번호 입력란, 로그인하기 버튼, 회원 가입과 비밀번호 찾기 링크가 있는 로그인 화면" class="screen screen--small"></a> | <a href="registration/"><img src="../../assets/screens/registration.png" alt="이메일과 비밀번호가 입력된 회원 가입 화면" class="screen screen--small"></a> | <a href="verification/"><img src="../../assets/screens/verification.png" alt="인증 코드를 보냈다는 안내와 인증 코드 입력란, 인증하기와 코드 다시 받기 버튼이 있는 이메일 인증 화면" class="screen screen--small"></a> | <a href="recovery/"><img src="../../assets/screens/recovery.png" alt="복구 코드를 보냈다는 안내와 복구 코드 입력란이 있는 비밀번호 찾기 화면" class="screen screen--small"></a> |

| [설정 변경](settings.md) | [인가](consent.md) | [오류](error.md) |
| :---: | :---: | :---: |
| <a href="settings/"><img src="../../assets/screens/settings.png" alt="본인 확인을 마쳤다는 안내와 새 비밀번호 입력란이 있는 비밀번호 변경 화면" class="screen screen--small"></a> | <a href="consent/"><img src="../../assets/screens/consent.png" alt="클라이언트 이름에 로그인한다는 제목과 클라이언트가 할 수 있는 일의 목록, 계속하기와 취소 버튼이 있는 인가 화면" class="screen screen--small"></a> | <a href="error/"><img src="../../assets/screens/error.png" alt="요청을 처리하지 못했다는 안내와 오류 ID, 영어 오류 설명이 표시된 오류 화면" class="screen screen--small"></a> |

## 화면과 설정

화면마다 주소를 설정 항목에 지정합니다. Kratos와 Hydra는 그 주소 뒤에 쿼리 문자열을 붙여 브라우저를 보냅니다.

| 화면 | 설정 | 브라우저가 오는 경우 | 붙는 쿼리 문자열 |
| --- | --- | --- | --- |
| [로그인](login.md) | `KRATOS_LOGIN_UI_URL` | Hydra가 인가 요청을 받았을 때 | `login_challenge` |
| [회원 가입](registration.md) | `KRATOS_REGISTRATION_UI_URL` | 로그인 화면의 회원 가입 링크 | 화면이 정함 |
| [이메일 인증](verification.md) | `KRATOS_VERIFICATION_UI_URL` | 회원 가입 직후, 이메일 인증 전 로그인 | `flow` |
| [계정 복구](recovery.md) | `KRATOS_RECOVERY_UI_URL` | 로그인 화면의 계정 복구 링크 | 화면이 정함 |
| [설정 변경](settings.md) | `KRATOS_SETTINGS_UI_URL` | 계정 복구 코드를 제출한 뒤 | `flow` |
| [2단계 인증](second-factor.md) | 로그인 화면, 설정 변경 화면과 같은 주소 | 2단계 인증을 등록한 회원의 1단계 인증 뒤(`SECOND_FACTOR_ENABLED`) | `flow` |
| [오류](error.md) | `KRATOS_ERROR_UI_URL` | Kratos가 플로우를 진행할 수 없을 때 | `id` |
| [인가](consent.md) | `CONSENT_UI_URL` | 인가 화면이 필요한 클라이언트의 인가 요청, URL `client_id` 클라이언트의 로그아웃 요청 | `consent_challenge`, `logout_challenge` |

- 비워 둔 Kratos 화면 주소는 `AUTH_PUBLIC_URL/`이 됩니다. 그 주소에는 화면이 없으므로 브라우저는 404를 받습니다.
- `CONSENT_UI_URL`을 비워 두면 인가 화면이 필요한 클라이언트의 인가 요청과 URL `client_id` 클라이언트의 로그아웃 요청이 거부됩니다([인가 화면](../../features/consent.md#인가-화면)).
- 한 페이지가 여러 화면을 맡아도 됩니다. 그 경우 여러 설정에 같은 주소를 지정하고 페이지가 쿼리 문자열로 구분합니다.

## 화면 전환

```mermaid
flowchart TD
    client(["클라이언트의 인가 요청"])
    login["로그인"]
    registration["회원 가입"]
    verification["이메일 인증"]
    recovery["계정 복구"]
    settings["설정 변경"]
    consent["인가"]
    done(["클라이언트로 복귀"])

    client --> login
    login -- "회원 가입 링크" --> registration
    registration -- "가입 완료" --> verification
    login -- "이메일 인증 전 계정" --> verification
    verification -- "인증 완료" --> login
    login -- "비밀번호 찾기 링크" --> recovery
    recovery -- "코드 확인" --> settings
    settings -- "변경 완료" --> login
    login -- "로그인 성공, 인가 화면 필요" --> consent
    login -- "로그인 성공" --> done
    consent --> done
```

로그인 화면이 받은 `login_challenge`는 다른 화면으로 이동할 때 주소에 함께 넘어가며, 로그인 화면으로 돌아왔을 때 처음의 인가 요청이 이어집니다. 오류 화면은 Kratos가 플로우를 진행할 수 없을 때 어느 단계에서든 열립니다.

## 예시 구현

`examples/screens/`에 이 요구 사항을 구현한 예시가 있습니다. 프레임워크와 빌드 없이 동작하는 HTML, CSS, JavaScript입니다. 웹 서버에 올리고 auth에 연결하는 순서는 [화면 배포](../../start/screens.md)에 있습니다.

| 파일 | 내용 |
| --- | --- |
| `config.js` | auth 주소(`AUTH_URL`). 이 값과 각 HTML의 `Content-Security-Policy`에 있는 `connect-src`를 함께 바꿉니다 |
| `auth.js` | 화면들이 함께 쓰는 요청과 응답 처리, 메시지 문구 |
| `<화면>.html`, `<화면>.js` | 화면별 페이지 |
| `style.css` | 모양 |

## 참조

| 자료 | 다루는 내용 |
| --- | --- |
| [Bring your own UI](https://www.ory.com/docs/kratos/bring-your-own-ui/custom-ui-basic-integration) | Kratos 화면을 직접 만드는 방법 |
| [ory/elements](https://github.com/ory/elements) | Ory의 화면 구성 요소 라이브러리(React) |
| [ory/kratos-selfservice-ui-node](https://github.com/ory/kratos-selfservice-ui-node) | Ory의 참조 구현(Node.js) |
