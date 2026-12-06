<!-- go run ./cmd/docgen docs/_generated 가 만든다. 손으로 고치지 않는다 -->

| 메서드 | 요청 경로 | 전달 대상 | 전달 경로 | 쿼리 문자열 | 요청 |
| --- | --- | --- | --- | --- | --- |
| POST | `/identity/admin/identities` | Kratos 관리 API | `/admin/identities` | 거부 | identity 생성 |
| GET | `/identity/admin/identities` | Kratos 관리 API | `/admin/identities` | 허용 | identity 목록 조회(쿼리 문자열의 page_size, page_token으로 페이지 이동) |
| DELETE | `/identity/admin/identities/{id}` | Kratos 관리 API | `/admin/identities/{id}` | 거부 | identity 삭제 |
| DELETE | `/identity/admin/identities/{id}/sessions` | Kratos 관리 API | `/admin/identities/{id}/sessions` | 거부 | identity의 세션 모두 만료 |
| DELETE | `/identity/admin/identities/{id}/credentials/totp` | Kratos 관리 API | `/admin/identities/{id}/credentials/totp` | 거부 | identity의 TOTP 삭제 |
| DELETE | `/identity/admin/identities/{id}/credentials/lookup_secret` | Kratos 관리 API | `/admin/identities/{id}/credentials/lookup_secret` | 거부 | identity의 복구 코드 삭제 |
| DELETE | `/identity/admin/oauth2/auth/sessions/consent` | Hydra 관리 API | `/admin/oauth2/auth/sessions/consent` | 허용 | subject의 클라이언트 승인과 그 승인으로 발급한 토큰 철회(쿼리 문자열의 subject, all, client) |
| DELETE | `/identity/admin/oauth2/auth/sessions/login` | Hydra 관리 API | `/admin/oauth2/auth/sessions/login` | 허용 | subject의 Hydra 로그인 세션 철회(쿼리 문자열의 subject) |
