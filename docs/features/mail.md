# 메일

`KRATOS_SMTP_URI`의 형식은 SMTP 서버의 연결 방식에 따라 다릅니다.

| 연결 방식 | 형식 |
| --- | --- |
| TLS(465 포트) | `smtps://user:password@host:465/` |
| 암호화하지 않는 내부 SMTP 서버 | `smtp://host:25/?disable_starttls=true` |

메일 발송에 실패하면 Kratos의 로그에만 기록되며, 클라이언트 응답에는 나타나지 않습니다.

`MAIL_SUBMIT_HOOK_URL`을 설정하면 메일 발송이 필요한 요청이 성공할 때마다 policy 서비스가 해당 URL을 호출합니다([외부 호출](../reference/outbound.md)).

!!! note "인증 전 로그인의 메일"
    인증하지 않은 계정이 로그인을 시도할 때 Kratos가 보내는 인증 코드 메일에는 메일 제출 훅이 호출되지 않습니다.

## 메일 템플릿

메일의 제목과 본문은 `kratos/kratos.yml`의 `courier.templates`에서 바꿉니다. 지정하지 않으면 Kratos의 기본 메일(영문)을 보냅니다. 이메일 인증 코드는 `verification_code`, 계정 복구 코드는 `recovery_code` 템플릿으로 보냅니다.

```yaml
courier:
  templates:
    verification_code:
      valid:
        email:
          subject: base64://<제목>
          body:
            html: base64://<HTML 본문>
            plaintext: base64://<텍스트 본문>
```

본문에 쓸 수 있는 변수는 [Ory Kratos 문서](https://www.ory.com/docs/kratos/emails-sms/custom-email-templates)에 있습니다.

## 메일 제출 훅

`MAIL_SUBMIT_HOOK_URL`을 설정했을 때만 호출합니다. 회원 가입, 이메일 인증, 계정 복구, 설정 변경 POST 요청에 Kratos가 200 또는 303으로 응답하면, 설정한 URL로 본문이 `{}`인 POST 요청을 한 번 보냅니다. `MAIL_SUBMIT_HOOK_HEADER`를 설정했다면 해당 헤더를 함께 보냅니다. 2xx가 아닌 응답은 실패로 처리합니다. 실패하면 `메일 제출 훅 요청 실패:`로 시작하는 로그를 남기며, 클라이언트 응답에는 영향을 주지 않습니다.

!!! note "훅 호출 중 응답 지연"
    policy 서비스는 훅 호출이 끝난 뒤에 Kratos의 응답을 클라이언트로 전달합니다. 훅의 응답이 늦어지면 클라이언트 응답도 그만큼 늦어지며, [외부 호출](../reference/outbound.md)의 제한 시간을 초과하면 실패로 처리합니다.
