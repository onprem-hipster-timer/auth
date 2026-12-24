# 양자내성

양자내성 키 교환은 X25519MLKEM768(X25519와 ML-KEM-768을 함께 쓰는 하이브리드 그룹)입니다.

## 구간별 키 교환

[네트워크 네임스페이스 밖의 구간](containers.md#네임스페이스-밖의-구간) 중 auth가 연결하는 구간입니다.

| 구간 | 설정 | 키 교환 |
| --- | --- | --- |
| Envoy → 애플리케이션 훅 | `KRATOS_HOOK_URL`(`https://` 주소) | X25519MLKEM768을 제안합니다. 받는 서버가 TLS 1.3과 X25519MLKEM768을 지원하면 X25519MLKEM768로 연결하고, 지원하지 않으면 고전 키 교환으로 연결합니다 |
| Envoy → 관리 토큰의 JWKS | `ADMIN_JWT_JWKS_URI`(`https://` 주소) | X25519MLKEM768을 제안합니다. 받는 서버가 TLS 1.3과 X25519MLKEM768을 지원하면 X25519MLKEM768로 연결하고, 지원하지 않으면 고전 키 교환으로 연결합니다 |
| Envoy → Client ID Metadata Document 주소, `private_key_jwt` 클라이언트의 `jwks_uri` 주소(Smokescreen의 터널) | 없음 | X25519MLKEM768을 제안합니다. 받는 서버가 TLS 1.3과 X25519MLKEM768을 지원하면 X25519MLKEM768로 연결하고, 지원하지 않으면 고전 키 교환으로 연결합니다 |
| Envoy → DNS over HTTPS resolver | `CLIENT_ID_METADATA_RESOLVER`, `CLIENT_ID_METADATA_NEW_DOMAIN_RESOLVER` | X25519MLKEM768을 제안합니다. 받는 서버가 TLS 1.3과 X25519MLKEM768을 지원하면 X25519MLKEM768로 연결하고, 지원하지 않으면 고전 키 교환으로 연결합니다 |
| Kratos, Hydra → PostgreSQL | `DATABASE_OPTIONS`(`sslmode=require` 또는 `verify-full`) | X25519MLKEM768을 제안합니다. 서버가 지원하면(OpenSSL 3.5 이상으로 빌드한 PostgreSQL) X25519MLKEM768로 연결하고, 지원하지 않으면 고전 키 교환으로 연결합니다 |
| policy 서비스 → Turnstile siteverify, 메일 제출 훅 | `TURNSTILE_VERIFY_URL`, `MAIL_SUBMIT_HOOK_URL` | X25519MLKEM768을 제안합니다. 서버가 지원하지 않으면 고전 키 교환으로 연결합니다 |

Envoy, Kratos, Hydra, policy 서비스가 연결하는 구간에서는 X25519MLKEM768을 강제하지 않습니다. 이 구간을 X25519MLKEM768로만 연결하려면 받는 서버가 허용하는 그룹을 X25519MLKEM768로 제한합니다.

## 범위 밖의 구간

네트워크 네임스페이스 안의 통신은 `127.0.0.1`의 평문 연결이며 TLS를 쓰지 않습니다([네트워크 구성](containers.md#네트워크-구성)).

클라이언트와의 TLS는 [앞단 프록시](../features/proxy.md)가 종료합니다. 클라이언트와의 키 교환은 앞단 프록시의 설정이 정합니다.

앞단 프록시와 Envoy 사이를 TLS나 암호화된 터널로 연결한다면 그 구간의 키 교환도 그 프록시나 터널의 설정이 정합니다.

## 고전 방식으로 남는 부분

| 항목 | 내용 |
| --- | --- |
| 서버 인증서 | 공인 CA가 발급한 인증서의 서명은 고전 서명입니다. 키 교환이 X25519MLKEM768이어도 인증서는 고전 서명으로 확인합니다 |
| 액세스 토큰, ID 토큰 | Hydra가 RS256으로 서명합니다([토큰 클레임](../features/clients.md#토큰-클레임)) |
| 관리 경로의 토큰 | Envoy(v1.40.2)의 `jwt_authn`은 ML-DSA 서명을 확인하지 못합니다. `ADMIN_JWT_JWKS_URI`의 키와 관리 토큰은 고전 알고리즘이어야 합니다 |
| 소셜 로그인 | 로그인 공급자가 발급하는 토큰의 서명은 공급자가 정합니다 |

## 구간 확인

OpenSSL 3.5 이상의 `openssl s_client`로 서버가 X25519MLKEM768로 연결되는지 확인합니다.

```bash
openssl s_client -groups X25519MLKEM768 -connect hooks.example.com:443 </dev/null
```

X25519MLKEM768로 연결되면 출력에 `Negotiated TLS1.3 group: X25519MLKEM768`이 나옵니다. PostgreSQL 서버는 `-starttls postgres`를 붙이고 PostgreSQL 포트로 확인합니다.

이 저장소의 CI는 `deploy/compose.yaml`의 Kratos, Hydra, Envoy 이미지와 policy 서비스의 HTTP 클라이언트가 X25519MLKEM768만 받는 서버에 연결되는지 확인합니다([통합 테스트](../contribute/checks.md#통합-테스트)).
