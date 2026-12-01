// 오류 화면(KRATOS_ERROR_UI_URL). Kratos가 ?id=에 붙인 오류를 읽어 보인다
import { AUTH_URL } from "./config.js";
import { call, show } from "./auth.js";

const id = new URLSearchParams(location.search).get("id");
const support = document.getElementById("support");

async function start() {
  const res = id ? await call(`${AUTH_URL}/identity/self-service/errors?id=${encodeURIComponent(id)}`) : { status: 404, body: {} };
  if (res.status !== 200) return show("오류 내용을 찾을 수 없습니다. 처음부터 다시 시도하세요.", "error");
  show("처음부터 다시 시도하세요. 문제가 계속되면 관리자에게 아래 오류 ID를 알려 주세요.", "error");
  // 오류 ID는 주소의 ?id=와 같은 값이다. 관리자는 이 값으로 Kratos에 저장된 오류를 찾는다
  document.getElementById("error-id").textContent = res.body.id;
  // Kratos의 오류 설명(영어)
  const { code, message, reason } = res.body.error ?? {};
  document.getElementById("detail").textContent = [code, message, reason].filter(Boolean).join(" | ");
  support.hidden = false;
}

start();
