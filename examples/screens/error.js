// 오류 화면(KRATOS_ERROR_UI_URL). Kratos가 ?id=에 붙인 오류를 읽어 보인다
import { AUTH_URL } from "./config.js";
import { call, show } from "./auth.js";

const id = new URLSearchParams(location.search).get("id");
const detail = document.getElementById("detail");

async function start() {
  const res = id ? await call(`${AUTH_URL}/identity/self-service/errors?id=${encodeURIComponent(id)}`) : { status: 404, body: {} };
  if (res.status !== 200) return show("오류 내용을 찾을 수 없습니다. 처음부터 다시 시도하세요.", "error");
  show("처음부터 다시 시도하세요. 문제가 계속되면 아래 내용을 관리자에게 알려 주세요.", "error");
  // Kratos의 오류 설명(영어)
  const { code, message, reason } = res.body.error ?? {};
  detail.textContent = [code, message, reason].filter(Boolean).join(" | ");
  detail.hidden = false;
}

start();
