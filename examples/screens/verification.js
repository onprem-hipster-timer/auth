// 이메일 인증 화면(KRATOS_VERIFICATION_UI_URL). 가입 직후와 인증하지 않은 계정의 로그인 뒤에는 Kratos가 이미 코드를 보낸
// 플로우(?flow=)로 오고, 직접 열면 이메일을 받아 코드를 보낸다
import { getFlow, loadFlow, screen, settle, show, showError, showMessages, submit } from "./auth.js";

const challenge = new URLSearchParams(location.search).get("login_challenge");
const emailForm = document.getElementById("email-form");
const codeForm = document.getElementById("code-form");
const login = document.getElementById("login");
let flow;

login.href = screen("login.html", { login_challenge: challenge });

// 플로우의 state에 맞는 입력 칸을 보인다
function render() {
  emailForm.hidden = flow.state !== "choose_method";
  codeForm.hidden = flow.state !== "sent_email";
  if (flow.state === "passed_challenge") {
    show("이메일을 인증했습니다. 로그인하세요.");
    login.focus();
  } else {
    (emailForm.hidden ? codeForm.code : emailForm.email).focus();
  }
}

async function start() {
  const res = await loadFlow("verification");
  if (res.status !== 200) return showError(res);
  flow = res.body;
  showMessages(flow);
  render();
}

async function send(values) {
  let res = await submit(flow, { method: "code", ...values });
  // 인증하지 않은 계정의 로그인에서 온 플로우는 코드가 맞아도 Kratos가 404로 응답한다. 플로우를 다시 읽어 결과를 확인한다
  if (res.status === 404) res = await getFlow("verification", flow.id);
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

start();
