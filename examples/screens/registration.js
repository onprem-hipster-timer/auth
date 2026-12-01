// 회원 가입 화면(KRATOS_REGISTRATION_UI_URL). 가입한 뒤에는 로그인되지 않고 이메일 인증 화면으로 간다.
// 로그인 화면에서 받은 login_challenge를 주소에 실어 인증을 마친 뒤 인가 요청으로 돌아간다
import { loadFlow, logout, screen, settle, show, showError, showMessages, submit } from "./auth.js";

const challenge = new URLSearchParams(location.search).get("login_challenge");
const form = document.getElementById("form");
const logoutButton = document.getElementById("logout");
let flow;

document.getElementById("login").href = screen("login.html", { login_challenge: challenge });

async function start() {
  const res = await loadFlow("registration");
  // 세션 쿠키가 남은 브라우저에는 가입 플로우가 만들어지지 않는다. 로그아웃한 뒤 다시 만든다
  logoutButton.hidden = res.body.error?.id !== "session_already_available";
  if (res.status !== 200) return showError(res);
  flow = res.body;
  form.hidden = false;
  showMessages(flow);
  form.email.focus();
}

form.addEventListener("submit", async (event) => {
  event.preventDefault();
  const res = await submit(flow, { method: "password", traits: { email: form.email.value }, password: form.password.value });
  const next = res.status === 200 && res.body.continue_with?.find((item) => item.action === "show_verification_ui");
  if (next) return location.assign(screen("verification.html", { flow: next.flow.id, login_challenge: challenge }));
  flow = (await settle(res, start)) ?? flow;
});

logoutButton.addEventListener("click", async () => {
  await logout();
  show("");
  start();
});

start();
