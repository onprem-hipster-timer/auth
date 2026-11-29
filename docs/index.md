# auth

auth는 한 네트워크 네임스페이스 안에서 Envoy, policy 서비스, Ory Kratos, Ory Hydra를 함께 돌리는 인증 서비스입니다. Envoy가 모든 요청을 받아 `/identity/` 아래 경로는 Kratos로, 그 밖의 경로는 Hydra로 넘깁니다. Kratos로 가는 요청은 넘기기 전에 policy 서비스가 검사합니다.

## 적용 가이드

이 서비스를 띄우고 운영하는 사람을 위한 문서입니다.

- [설치](operate/running.md): 배포 파일 복사, 값 설정, 실행, 동작 확인
- [구성과 요청 경로](operate/architecture.md): 컨테이너 네 개, 포트, 경로 구분, 요청 한 건의 흐름
- [설정](operate/configuration.md): policy 서비스의 환경 변수, Kratos·Hydra 설정
- [상한과 응답](operate/limits.md): 시간·본문 상한, 검사 순서, 요청 한도, 거절 응답
- [로그와 바깥 호출](operate/logs-and-outbound.md): 접근 기록, 오류 로그, policy 서비스가 바깥으로 보내는 요청
- [이미지와 Envoy 설정](operate/build.md): policy 이미지, Envoy 설정 파일
- [버전 갱신](operate/upgrades.md): Envoy, Kratos, Hydra와 policy 이미지의 버전 갱신

## 기여 가이드

코드를 고치는 사람을 위한 문서입니다.

- [저장소 구조](contribute/structure.md): 디렉터리와 프로세스, 요청 한도 저장소
- [검사 실행](contribute/checks.md): CI의 검사, 통합 테스트, 문서 빌드
- [규칙 추가와 변경](contribute/rules.md): 검사 단계의 순서, 테스트 위치, 변경에 따르는 작업
- [의존성 갱신](contribute/dependencies.md): Dependabot과 수동 갱신 항목
