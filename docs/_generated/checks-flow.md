<!-- go run ./cmd/docgen docs/_generated 가 만든다. 손으로 고치지 않는다 -->

```mermaid
flowchart TB
    start(["Kratos로 가는 요청"])
    subgraph row1 [" "]
        direction LR
        s1["<b>1. IP별 요청 제한</b><br/>거부 시 429<br/>RATE_LIMIT_ENABLED"]
        s2["<b>2. 본문 형식</b><br/>거부 시 400 invalid_request_body<br/>400 invalid_method<br/>400 undefined_field<br/>400 invalid_field_type"]
        s1 --> s2
        s3["<b>3. 식별자 문자</b><br/>거부 시 400 invalid_identifier"]
        s2 --> s3
        s4["<b>4. 식별자별 요청 제한</b><br/>거부 시 429<br/>RATE_LIMIT_ENABLED"]
        s3 --> s4
    end
    subgraph row2 [" "]
        direction LR
        s5["<b>5. 쿼리 문자열</b><br/>거부 시 400 invalid_request_body"]
        s6["<b>6. 게스트 로그인</b><br/>거부 시 400 invalid_request_body<br/>GUEST_ENABLED"]
        s5 --> s6
        s7["<b>7. 설정 변경 세션</b><br/>거부 시 403 settings_require_email_recovery<br/>403 guest_handle_immutable<br/>502"]
        s6 --> s7
        s8["<b>8. 설정 변경 요청 제한</b><br/>거부 시 429<br/>RATE_LIMIT_ENABLED"]
        s7 --> s8
    end
    subgraph row3 [" "]
        direction LR
        s9["<b>9. Turnstile</b><br/>거부 시 403 guest_verification_failed<br/>503 guest_verification_unavailable<br/>GUEST_ENABLED"]
        s10["<b>10. 게스트 주소</b><br/>거부 시 400 address_not_accepted"]
        s9 --> s10
        s11["<b>11. 소셜 로그인</b><br/>거부 시 "]
        s10 --> s11
    end
    done(["Kratos로 전달"])
    start --> row1
    row1 --> row2
    row2 --> row3
    row3 --> done
    classDef step fill:transparent,stroke:#00ADD8,stroke-width:2px
    classDef edge fill:transparent,stroke:#607D8B,stroke-width:2px
    classDef row fill:transparent,stroke:transparent
    class s1,s2,s3,s4,s5,s6,s7,s8,s9,s10,s11 step
    class start,done edge
    class row1,row2,row3 row
```
