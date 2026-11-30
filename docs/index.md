# auth

{%
   include-markdown "../README.md"
   start="<!-- docs:start -->"
   end="<!-- docs:end -->"
%}

## 시작

- [설치](start/install.md) (배포 파일 복사, 값 설정, 실행, 동작 확인, 로그인 연결, 설정 변경)
- [버전 갱신](start/upgrades.md) (Envoy, Kratos, Hydra, policy 이미지)

## Flow

- [요청 경로](flow/request.md) (컨테이너, 경로 구분, 요청 처리, 상태 확인)
- [로그인](flow/login.md) (인가 코드 Flow, 로그인 화면의 요청, 비밀번호 변경, 게스트 로그인)
- [검사 순서](flow/checks.md) (policy 서비스의 검사 단계와 거부 응답)

## 연동

- [클라이언트 앱](integrate/client.md) (인가 요청, 콜백, 토큰 요청과 갱신, 로그아웃)
- [로그인 화면](integrate/login-ui.md) (로그인, 회원 가입, 게스트 로그인, 기존 세션)
- [애플리케이션 서버](integrate/server.md) (토큰 검증, 게스트 계정 관리, 애플리케이션 훅)

## 기능

- [앞단 프록시와 CORS](features/proxy.md)
- [요청 제한](features/rate-limits.md)
- [게스트](features/guest.md) (게스트 계정, 애플리케이션 훅, Turnstile)
- [클라이언트와 토큰](features/clients.md) (클라이언트 등록, 토큰 클레임, 검증, 유효 시간, 로그아웃)
- [동의](features/consent.md) (동의 없는 수락, 동의 화면)
- [관리 API](features/admin-api.md)
- [메일](features/mail.md) (SMTP, 메일 제출 훅)

## 참조

- [환경 변수](reference/env.md)
- [포트와 시간 제한](reference/limits.md)
- [외부 호출](reference/outbound.md)
- [오류 응답](reference/responses.md)
- [로그](reference/logs.md)
- [Kratos와 Hydra 설정](reference/ory.md) (설정 파일, config가 추가하는 설정과 Jsonnet)
- [컨테이너와 이미지](reference/containers.md)

## 기여

- [저장소 구조](contribute/structure.md) (디렉터리 구성)
- [검사 실행](contribute/checks.md) (CI 검사, 통합 테스트, 문서 빌드)
- [규칙 추가와 변경](contribute/rules.md) (검사 단계의 순서, 테스트, 변경에 따르는 작업)
- [요청 제한 저장소](contribute/limit-store.md) (집계 저장소 구현 추가)
- [의존성 갱신](contribute/dependencies.md) (Dependabot, 수동 갱신 항목)
