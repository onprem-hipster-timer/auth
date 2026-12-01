// 설정 변경 화면(KRATOS_SETTINGS_UI_URL). 계정 복구 화면이 보낸 설정 플로우(?flow=)로 비밀번호를 바꾼다.
// 비밀번호 로그인으로 만든 세션의 변경은 policy 서비스가 거절한다(settings_require_email_recovery)
import { loadFlow, screen, settle, show, showError, showMessages, submit } from "./auth.js";

const challenge = new URLSearchParams(location.search).get("login_challenge");
const form = document.getElementById("form");
const login = document.getElementById("login");
let flow;

login.href = screen("login.html", { login_challenge: challenge });
document.getElementById("recovery").href = screen("recovery.html", { login_challenge: challenge });

async function start() {
  const res = await loadFlow("settings");
  if (res.status !== 200) return showError(res);
  flow = res.body;
  form.email.value = flow.identity.traits.email ?? "";
  form.hidden = false;
  showMessages(flow);
  form.password.focus();
}

form.addEventListener("submit", async (event) => {
  event.preventDefault();
  flow = (await settle(await submit(flow, { method: "password", password: form.password.value }), start)) ?? flow;
  if (flow.state === "success") {
    form.hidden = true;
    show("비밀번호를 바꿨습니다. 새 비밀번호로 로그인하세요.");
    login.focus();
  }
});

start();
