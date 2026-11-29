<!-- go run ./cmd/docgen docs/_generated 가 만든다. 손으로 고치지 않는다 -->

```mermaid
flowchart TB
    start(["Kratos로 가는 요청"])
    s1["<b>1. IP별 요청 제한</b><br/>거부 시 429 · 502<br/>RATE_LIMIT_ENABLED"]
    s2["<b>2. 본문 형식</b><br/>거부 시 400 invalid_request_body"]
    s3["<b>3. 식별자 문자</b><br/>거부 시 400 invalid_identifier"]
    s4["<b>4. 식별자별 요청 제한</b><br/>거부 시 429 · 502<br/>RATE_LIMIT_ENABLED"]
    s5["<b>5. 쿼리 문자열</b><br/>거부 시 400 invalid_request_body"]
    s6["<b>6. 게스트 로그인</b><br/>거부 시 400 invalid_request_body<br/>GUEST_ENABLED"]
    s7["<b>7. 설정 변경 세션</b><br/>거부 시 403 settings_require_email_recovery · 403 guest_handle_immutable · 502"]
    s8["<b>8. 설정 변경 요청 제한</b><br/>거부 시 429 · 502<br/>RATE_LIMIT_ENABLED"]
    s9["<b>9. Turnstile</b><br/>거부 시 403 guest_verification_failed · 503 guest_verification_unavailable<br/>GUEST_ENABLED"]
    s10["<b>10. 게스트 주소</b><br/>거부 시 400 address_not_accepted"]
    s11["<b>11. 소셜 로그인</b><br/>거부 시 400 invalid_request_body"]
    done(["Kratos로 전달"])
    start --> s1
    s1 --> s2
    s2 --> s3
    s3 --> s4
    s4 --> s5
    s5 --> s6
    s6 --> s7
    s7 --> s8
    s8 --> s9
    s9 --> s10
    s10 --> s11
    s11 --> done
    classDef step fill:transparent,stroke:#00ADD8,stroke-width:2px
    classDef edge fill:transparent,stroke:#607D8B,stroke-width:2px
    class s1,s2,s3,s4,s5,s6,s7,s8,s9,s10,s11 step
    class start,done edge
```
