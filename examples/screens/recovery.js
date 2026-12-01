// 계정 복구 화면(KRATOS_RECOVERY_UI_URL). 메일로 받은 코드를 확인하면 Kratos가 복구 세션을 만들고, 비밀번호를 바꿀 설정 플로우를
// continue_with로 알려 준다. 비밀번호는 이 복구 세션에서만 바꿀 수 있다
import { loadFlow, logout, screen, settle, show, showError, showMessages, submit } from "./auth.js";

const challenge = new URLSearchParams(location.search).get("login_challenge");
const emailForm = document.getElementById("email-form");
const codeForm = document.getElementById("code-form");
const logoutButton = document.getElementById("logout");
let flow;

document.getElementById("login").href = screen("login.html", { login_challenge: challenge });

// 플로우의 state에 맞는 입력 칸을 보인다
function render() {
  emailForm.hidden = flow.state !== "choose_method";
  codeForm.hidden = flow.state !== "sent_email";
  (emailForm.hidden ? codeForm.code : emailForm.email).focus();
}

async function start() {
  const res = await loadFlow("recovery");
  // 세션 쿠키가 남은 브라우저에는 복구 플로우가 만들어지지 않는다. 로그아웃한 뒤 다시 만든다
  logoutButton.hidden = res.body.error?.id !== "session_already_available";
  if (res.status !== 200) return showError(res);
  flow = res.body;
  showMessages(flow);
  render();
}

async function send(values) {
  const res = await submit(flow, { method: "code", ...values });
  const next = res.status === 200 && res.body.continue_with?.find((item) => item.action === "show_settings_ui");
  if (next) return location.assign(screen("settings.html", { flow: next.flow.id, login_challenge: challenge }));
  flow = (await settle(res, start)) ?? flow;
  render();
}

emailForm.addEventListener("submit", (event) => {
  event.preventDefault();
  send({ email: emailForm.email.value });
});

codeForm.addEventListener("submit", (event) => {
  event.preventDefault();
  send({ code: codeForm.code.value });
});

document.getElementById("resend").addEventListener("click", () => {
  const email = flow.ui.nodes.find((node) => node.attributes.name === "email");
  send({ email: email.attributes.value });
});

logoutButton.addEventListener("click", async () => {
  await logout();
  show("");
  start();
});

start();
