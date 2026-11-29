<!-- go run ./cmd/docgen docs/_generated 가 만든다. 손으로 고치지 않는다 -->

```mermaid
flowchart TB
    start(["Kratos로 가는 요청"])
    s1["1. IP별 요청 제한<br/>RATE_LIMIT_ENABLED"]
    r1["429<br/>502"]
    s2["2. 본문 형식"]
    r2["400 invalid_request_body"]
    s3["3. 식별자 문자"]
    r3["400 invalid_identifier"]
    s4["4. 식별자별 요청 제한<br/>RATE_LIMIT_ENABLED"]
    r4["429<br/>502"]
    s5["5. 쿼리 문자열"]
    r5["400 invalid_request_body"]
    s6["6. 게스트 로그인<br/>GUEST_ENABLED"]
    r6["400 invalid_request_body"]
    s7["7. 설정 변경 세션"]
    r7["403 settings_require_email_recovery<br/>502"]
    s8["8. 설정 변경 요청 제한<br/>RATE_LIMIT_ENABLED"]
    r8["429<br/>502"]
    s9["9. Turnstile<br/>GUEST_ENABLED"]
    r9["403 guest_verification_failed<br/>503 guest_verification_unavailable"]
    s10["10. 게스트 주소"]
    r10["400 address_not_accepted"]
    s11["11. 소셜 로그인"]
    r11["400 invalid_request_body"]
    done(["Kratos로 전달"])
    start --> s1
    s1 -->|"통과"| s2
    s2 -->|"통과"| s3
    s3 -->|"통과"| s4
    s4 -->|"통과"| s5
    s5 -->|"통과"| s6
    s6 -->|"통과"| s7
    s7 -->|"통과"| s8
    s8 -->|"통과"| s9
    s9 -->|"통과"| s10
    s10 -->|"통과"| s11
    s11 -->|"통과"| done
    s1 -.->|"거부"| r1
    s2 -.->|"거부"| r2
    s3 -.->|"거부"| r3
    s4 -.->|"거부"| r4
    s5 -.->|"거부"| r5
    s6 -.->|"거부"| r6
    s7 -.->|"거부"| r7
    s8 -.->|"거부"| r8
    s9 -.->|"거부"| r9
    s10 -.->|"거부"| r10
    s11 -.->|"거부"| r11
    classDef step fill:transparent,stroke:#00ADD8,stroke-width:2px
    classDef refuse fill:transparent,stroke:#E53935,stroke-width:2px,stroke-dasharray:5 4
    classDef edge fill:transparent,stroke:#607D8B,stroke-width:2px
    class s1,s2,s3,s4,s5,s6,s7,s8,s9,s10,s11 step
    class r1,r2,r3,r4,r5,r6,r7,r8,r9,r10,r11 refuse
    class start,done edge
```
