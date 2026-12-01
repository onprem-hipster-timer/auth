# 오류 화면

<img src="../../../assets/screens/error.png" alt="요청을 처리하지 못했다는 안내와 오류 ID, 영어 오류 설명이 표시된 오류 화면" class="screen">

## 목적

Kratos가 플로우를 진행할 수 없을 때 사용자에게 알리고 처음부터 다시 시작하게 합니다.

## 진입

| 진입 경로 | 주소에 붙는 값 |
| --- | --- |
| Kratos가 보냄 | `id` |

## 화면 요소

| 요소 | 요구 사항 |
| --- | --- |
| 안내 문구 | 처음부터 다시 시도하라는 안내 |
| 오류 id | 응답의 `id`. 관리자가 이 값으로 오류를 찾을 수 있습니다 |
| 오류 설명 | 응답의 `error`(`code`, `message`, `reason`). 영어입니다 |
| 로그인 링크 | [로그인 화면](login.md)으로 이동 |

## 처리 순서

1. 주소의 `id`로 오류를 읽습니다.
2. 안내 문구와 오류 id, 오류 설명을 표시합니다.

## 인터페이스

| 용도 | 요청 |
| --- | --- |
| 오류 읽기 | `GET /identity/self-service/errors?id=<값>` |

## 응답 처리

모든 화면에 공통인 응답은 [공통 요구 사항](common.md#응답-처리)을 따릅니다.

| 응답 | 의미 | 처리 |
| --- | --- | --- |
| 200 | `id`와 `error`(`code`, `message`, `reason`) | 표시합니다 |
| 404 | 오류를 찾을 수 없음 | 처음부터 다시 시도하라고 안내합니다 |

## 화면 전환

| 조건 | 이동 |
| --- | --- |
| 로그인 링크 | [로그인 화면](login.md) |

## 보안

!!! warning "표시하는 내용"
    오류의 `id`와 `error`의 `code`, `message`, `reason`만 표시합니다. 응답에 `debug`가 있더라도 표시하지 않습니다.

??? note "오류 id"
    오류 id는 Kratos가 만든 임의의 값이며 주소의 `id`와 같습니다. 같은 값으로 `GET /identity/self-service/errors?id=<값>`을 요청하면 오류 내용을 다시 읽을 수 있습니다.

## 참조

| 자료 | 다루는 내용 | 기준 |
| --- | --- | --- |
| [User-facing errors](https://www.ory.com/docs/kratos/self-service/flows/user-facing-errors) | 오류 화면과 오류 조회 | Ory 문서 최신판 |
| [Kratos API 명세](https://github.com/ory/kratos/blob/v26.2.0/spec/api.json) | `getFlowError`의 응답 | Kratos v26.2.0 |
