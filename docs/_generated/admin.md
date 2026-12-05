<!-- go run ./cmd/docgen docs/_generated 가 만든다. 손으로 고치지 않는다 -->

| 메서드 | 요청 경로 | Kratos 관리 API 경로 | 쿼리 문자열 | 요청 |
| --- | --- | --- | --- | --- |
| POST | `/identity/admin/identities` | `/admin/identities` | 거부 | identity 생성 |
| GET | `/identity/admin/identities` | `/admin/identities` | 허용 | identity 목록 조회(쿼리 문자열의 page_size, page_token으로 페이지 이동) |
| DELETE | `/identity/admin/identities/{id}` | `/admin/identities/{id}` | 거부 | identity 삭제 |
| DELETE | `/identity/admin/identities/{id}/sessions` | `/admin/identities/{id}/sessions` | 거부 | identity의 세션 모두 만료 |
| DELETE | `/identity/admin/identities/{id}/credentials/totp` | `/admin/identities/{id}/credentials/totp` | 거부 | identity의 TOTP 삭제 |
| DELETE | `/identity/admin/identities/{id}/credentials/lookup_secret` | `/admin/identities/{id}/credentials/lookup_secret` | 거부 | identity의 복구 코드 삭제 |
