# auth

auth는 한 인스턴스 안에서 Envoy, policy 서비스, Ory Kratos, Ory Hydra를 함께 돌리는 인증 서비스입니다. Envoy가 모든 요청을 받아 `/identity/` 아래 경로는 Kratos로, 그 밖의 경로는 Hydra로 넘깁니다. Kratos로 가는 요청은 넘기기 전에 policy 서비스가 검사합니다.

## 적용 가이드

이 서비스를 띄우고 운영하는 사람을 위한 문서입니다.

- [구성과 요청 경로](operate/architecture.md): 컨테이너 네 개, 포트, 경로 나누기, 요청 하나가 지나는 길
- [네 프로세스 띄우기](operate/running.md): 한 네임스페이스에 네 프로세스를 띄우는 통합 테스트의 배치, 운영에서 바꿀 것
- [설정](operate/configuration.md): policy 서비스의 환경 변수, Kratos·Hydra에 필요한 설정
- [상한과 응답](operate/limits.md): 시간·본문 상한, 검사 순서, 요청 한도, 거절 응답
- [로그와 바깥 호출](operate/logs-and-outbound.md): 접근 기록, 오류 로그, policy 서비스가 바깥으로 보내는 요청
- [이미지와 Envoy 설정](operate/build.md): policy 이미지 만들기, Envoy 설정 파일 만들기
- [버전 올리기](operate/upgrades.md): Envoy·Kratos·Hydra를 올릴 때 확인할 것

## 기여 가이드

코드를 고치는 사람을 위한 문서입니다.

- [저장소 구조](contribute/structure.md): 디렉터리와 프로세스, 코드가 따르는 규칙
- [검사 실행](contribute/checks.md): CI가 돌리는 검사를 로컬에서 돌리는 방법, 통합 테스트, 문서 빌드
- [규칙 추가와 변경](contribute/rules.md): 검사 단계를 더하거나 바꾸는 순서
- [의존성 올리기](contribute/dependencies.md): Dependabot과 손으로 올리는 버전
