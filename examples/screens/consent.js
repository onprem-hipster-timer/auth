// 인가 화면(CONSENT_UI_URL). 인가 서비스가 ?consent_challenge=를 붙여 보낸다. 로그인 화면에서 만든 Kratos 세션 쿠키로 요청한다
import { AUTH_URL } from "./config.js";
import { call, go, showError } from "./auth.js";

const challenge = new URLSearchParams(location.search).get("consent_challenge");
const request = document.getElementById("request");

// 인가 서비스는 scope와 관계없이 토큰에 계정의 이메일 주소와 이름을 넣는다
const ACCOUNT = "내 이메일 주소와 이름 보기";

// scope별 설명. 빈 값인 scope는 목록에 넣지 않고(openid는 제목이 이미 말한다), 목록에 없는 scope는 이름을 그대로 보인다
const SCOPES = {
  openid: "",
  offline_access: "다시 로그인하지 않아도 로그인 상태 유지하기",
};

const item = (text) => Object.assign(document.createElement("li"), { textContent: text });

// 이름 뒤에 붙는 주격 조사. 한글로 끝나지 않으면 받침을 알 수 없어 "이(가)"를 붙인다
function subject(name) {
  const code = name.charCodeAt(name.length - 1) - 0xac00;
  if (code < 0 || code > 11171) return `${name}이(가)`;
  return code % 28 ? `${name}이` : `${name}가`;
}

async function start() {
  const res = await call(`${AUTH_URL}/consent/request?consent_challenge=${encodeURIComponent(challenge ?? "")}`);
  if (res.status !== 200) return showError(res);
  const name = res.body.client_name || res.body.client_id;
  document.getElementById("title").textContent = `${name}에 로그인`;
  document.getElementById("description").textContent = `내 계정으로 ${name}에 로그인합니다. ${subject(name)} 다음을 할 수 있습니다.`;
  const scopes = res.body.requested_scope.map((scope) => SCOPES[scope] ?? scope).filter((text) => text);
  document.getElementById("scopes").replaceChildren(item(ACCOUNT), ...scopes.map(item));
  request.hidden = false;
  document.getElementById("accept").focus();
}

// docs:consent:start
// 수락(계속하기) 또는 거부(취소)를 보내고, 응답의 redirect_to로 브라우저를 보낸다
async function decide(accept) {
  const res = await call(`${AUTH_URL}/consent`, { method: "POST", body: { consent_challenge: challenge, accept } });
  if (res.status !== 200) return showError(res);
  go(res.body.redirect_to);
}
// docs:consent:end

document.getElementById("accept").addEventListener("click", () => decide(true));
document.getElementById("deny").addEventListener("click", () => decide(false));

start();
