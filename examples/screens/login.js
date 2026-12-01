// 로그인 화면(KRATOS_LOGIN_UI_URL). Hydra가 보낸 주소에는 login_challenge가, Kratos가 보낸 주소에는 flow가 붙는다
import { loadFlow, screen, settle, show, showError, showMessages, submit } from "./auth.js";

const challenge = new URLSearchParams(location.search).get("login_challenge");
const form = document.getElementById("form");
let flow;

document.getElementById("registration").href = screen("registration.html", { login_challenge: challenge });
document.getElementById("recovery").href = screen("recovery.html", { login_challenge: challenge });

// refresh=true를 붙이면 세션 쿠키가 남은 브라우저에서도 로그인 플로우가 만들어진다
async function start() {
  const res = await loadFlow("login", { refresh: "true", login_challenge: challenge });
  if (res.status !== 200) return showError(res);
  flow = res.body;
  form.hidden = false;
  showMessages(flow);
  form.email.focus();
}

form.addEventListener("submit", async (event) => {
  event.preventDefault();
  const res = await submit(flow, { method: "password", identifier: form.email.value, password: form.password.value });
  if (res.body.error?.id === "session_verified_address_required") {
    // 인증하지 않은 이메일. Kratos가 인증 코드를 다시 보내고 그 인증 플로우를 continue_with로 알려 준다
    const next = res.body.error.details?.continue_with?.find((item) => item.action === "show_verification_ui");
    return location.assign(screen("verification.html", { flow: next?.flow.id, login_challenge: challenge }));
  }
  if (res.status === 200 && res.body.session) {
    // login_challenge 없이 연 화면. 이어 갈 인가 요청이 없다
    form.hidden = true;
    return show("로그인했습니다.");
  }
  flow = (await settle(res, start)) ?? flow;
});

start();
