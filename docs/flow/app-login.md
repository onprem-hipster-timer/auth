# 앱 로그인

앱은 Kratos의 API 플로우를 사용하고, 로그인하면 세션 토큰을 받습니다. 쿠키는 사용하지 않습니다. 아래 요청은 모두 Envoy를 거치며, 제출 요청에는 [검사 순서](checks.md)의 검사가 적용됩니다.

## 회원 가입과 이메일 인증

회원 가입 직후에는 세션 토큰이 발급되지 않습니다. Kratos가 인증 코드를 메일로 보내고, 앱이 그 코드를 제출해야 이메일 인증이 완료됩니다.

```mermaid
sequenceDiagram
    participant A as 앱
    participant K as auth(/identity/)
    participant M as 메일
    A->>K: GET /identity/self-service/registration/api
    K-->>A: 플로우 id
    A->>K: POST /identity/self-service/registration?flow=(플로우 id)<br/>method=password, traits.email, password
    K-->>A: 200, continue_with[0].action=show_verification_ui, 인증 플로우 id
    K->>M: 인증 코드
    A->>K: POST /identity/self-service/verification?flow=(인증 플로우 id)<br/>method=code, code
    K-->>A: 200, state=passed_challenge
```

## 로그인과 API 토큰

```mermaid
sequenceDiagram
    participant A as 앱
    participant K as auth(/identity/)
    participant S as 애플리케이션 서버
    A->>K: GET /identity/self-service/login/api
    K-->>A: 플로우 id
    A->>K: POST /identity/self-service/login?flow=(플로우 id)<br/>method=password, identifier, password
    K-->>A: 200, session_token
    A->>K: GET /identity/sessions/whoami?tokenize_as=api<br/>X-Session-Token
    K-->>A: tokenized(JWT)
    A->>S: Authorization: Bearer JWT
    S->>S: issuer의 JWKS로 서명 확인
```

- 인증하지 않은 계정의 비밀번호 로그인은 403(`session_verified_address_required`)으로 거부되며, 이때 Kratos가 인증 코드를 다시 보냅니다.
- 로그인에 성공하면 policy 서비스가 [접근 기록](../reference/logs.md#접근-기록)을 남깁니다.
- API 토큰 교환은 `API_TOKEN_AUDIENCE`를 설정했을 때만 동작합니다. 클레임과 검증 방법은 [API 토큰](../features/api-token.md)을 참고하세요.
- 비밀번호를 변경하거나 계정 복구를 완료하면 그 계정의 다른 세션이 모두 만료됩니다.

[설치](../start/install.md#5-동작-확인)의 동작 확인 명령이 이 순서를 그대로 실행합니다.
