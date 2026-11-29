# auth

auth는 게스트 계정을 지원하는 인증 서버입니다. Ory Kratos와 Ory Hydra를 그대로 사용하고, 그 앞에서 Kratos만으로는 처리할 수 없는 규칙을 적용합니다.

- **게스트 계정**: 이메일 없이 만드는 임시 계정입니다. 게스트 로그인에는 Turnstile 검증을 요구하고, 게스트는 이름만 변경할 수 있으며, 게스트 주소로는 이메일 인증이나 계정 복구를 요청할 수 없습니다.
- **회원 계정 보호**: 비밀번호는 메일로 받은 복구 코드로 본인 확인을 마친 세션에서만 변경할 수 있습니다. IP, 식별자, 계정 단위로 요청 횟수를 제한하고, 로그인과 회원 가입 기록을 남깁니다.
- **토큰 방식**: 쿠키를 사용하지 않습니다. 클라이언트는 Kratos의 API 플로우와 세션 토큰을 사용합니다.

OAuth 2.0과 OpenID Connect는 Hydra가 표준 그대로 제공합니다. 애플리케이션 서버는 auth의 구현에 의존하지 않으며, 발급자 주소만 알면 됩니다.

## 적용 가이드

서비스를 설치하고 운영하는 분을 위한 문서입니다.

- [설치](operate/running.md): 배포 파일 복사, 값 설정, 실행, 동작 확인
- [구성과 요청 경로](operate/architecture.md): 컨테이너 구성, 포트, 경로 구분, 요청 처리 흐름
- [설정](operate/configuration.md): policy 서비스의 환경 변수, Kratos와 Hydra 설정
- [제한과 응답](operate/limits.md): 시간 및 본문 크기 제한, 검사 순서, 요청 제한, 오류 응답
- [로그와 외부 호출](operate/logs-and-outbound.md): 접근 기록, 오류 로그, policy 서비스의 외부 호출
- [이미지와 Envoy 설정](operate/build.md): policy 이미지 빌드, Envoy 설정 파일
- [버전 갱신](operate/upgrades.md): Envoy, Kratos, Hydra, policy 이미지의 버전 갱신

## 기여 가이드

코드를 수정하는 분을 위한 문서입니다.

- [저장소 구조](contribute/structure.md): 디렉터리, 프로세스, 요청 제한 저장소
- [검사 실행](contribute/checks.md): CI 검사, 통합 테스트, 문서 빌드
- [규칙 추가와 변경](contribute/rules.md): 검사 단계의 순서, 테스트, 변경에 따르는 작업
- [의존성 갱신](contribute/dependencies.md): Dependabot, 수동 갱신 항목
