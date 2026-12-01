// 승인 화면(CONSENT_UI_URL). 승인 서비스가 ?consent_challenge=를 붙여 보낸다. 로그인 화면에서 만든 Kratos 세션 쿠키로 요청한다
import { AUTH_URL } from "./config.js";
import { call, go, showError } from "./auth.js";

const challenge = new URLSearchParams(location.search).get("consent_challenge");
const request = document.getElementById("request");

// 승인 서비스는 scope와 관계없이 토큰에 계정의 이메일 주소와 이름을 넣는다
const ACCOUNT = "내 이메일 주소와 이름 보기";

// scope별 설명. 목록에 없는 scope는 이름을 그대로 보인다
const SCOPES = {
  openid: "이 계정으로 로그인하기",
  offline_access: "다시 로그인하지 않아도 계속 접근하기",
};

const item = (text) => Object.assign(document.createElement("li"), { textContent: text });

async function start() {
  const res = await call(`${AUTH_URL}/consent/request?consent_challenge=${encodeURIComponent(challenge ?? "")}`);
  if (res.status !== 200) return showError(res);
  document.getElementById("client").textContent = res.body.client_name || res.body.client_id;
  document.getElementById("scopes").replaceChildren(item(ACCOUNT), ...res.body.requested_scope.map((scope) => item(SCOPES[scope] ?? scope)));
  request.hidden = false;
  document.getElementById("accept").focus();
}

// docs:consent:start
// 허용 또는 거부를 보내고, 응답의 redirect_to로 브라우저를 보낸다
async function decide(accept) {
  const res = await call(`${AUTH_URL}/consent`, { method: "POST", body: { consent_challenge: challenge, accept } });
  if (res.status !== 200) return showError(res);
  go(res.body.redirect_to);
}
// docs:consent:end

document.getElementById("accept").addEventListener("click", () => decide(true));
document.getElementById("deny").addEventListener("click", () => decide(false));

start();
