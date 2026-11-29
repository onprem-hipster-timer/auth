# auth

{%
   include-markdown "../README.md"
   start="<!-- docs:start -->"
   end="<!-- docs:end -->"
%}

## 적용 가이드

서비스를 설치하고 운영하는 분을 위한 문서입니다.

- [설치](operate/running.md) (배포 파일 복사, 값 설정, 실행, 동작 확인)
- [구성과 요청 경로](operate/architecture.md) (컨테이너 구성, 포트, 경로 구분, 요청 처리 흐름)
- [설정](operate/configuration.md) (policy 서비스의 환경 변수, Kratos와 Hydra 설정)
- [제한과 응답](operate/limits.md) (시간 및 본문 크기 제한, 검사 순서, 요청 제한, 오류 응답)
- [로그와 외부 호출](operate/logs-and-outbound.md) (접근 기록, 오류 로그, policy 서비스의 외부 호출)
- [이미지와 Envoy 설정](operate/build.md) (policy 이미지 빌드, Envoy 설정 파일)
- [버전 갱신](operate/upgrades.md) (Envoy, Kratos, Hydra, policy 이미지의 버전 갱신)

## 기여 가이드

코드를 수정하는 분을 위한 문서입니다.

- [저장소 구조](contribute/structure.md) (디렉터리 구성)
- [검사 실행](contribute/checks.md) (CI 검사, 통합 테스트, 문서 빌드)
- [규칙 추가와 변경](contribute/rules.md) (검사 단계의 순서, 테스트, 변경에 따르는 작업)
- [요청 제한 저장소](contribute/limit-store.md) (집계 저장소 구현 추가)
- [의존성 갱신](contribute/dependencies.md) (Dependabot, 수동 갱신 항목)
