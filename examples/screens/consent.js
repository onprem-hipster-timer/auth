// 인가 화면(CONSENT_UI_URL). 인가 서비스가 ?consent_challenge=를 붙여 보낸다. 로그인 화면에서 만든 Kratos 세션 쿠키로 요청한다
import { AUTH_URL } from "./config.js";
import { call, go, showError } from "./auth.js";

const challenge = new URLSearchParams(location.search).get("consent_challenge");
const request = document.getElementById("request");
const write = document.getElementById("write");
const optInOptions = document.getElementById("opt-in-options");
const accept = document.getElementById("accept");

// 인가 서비스는 scope와 관계없이 토큰에 계정의 이메일 주소와 이름을 넣는다(client_id가 https 주소인 클라이언트에는 넣지 않는다)
const ACCOUNT = "내 이메일 주소와 이름 보기";

// scope별 설명. 빈 값인 scope는 목록에 넣지 않고(openid는 제목이 이미 말한다), 목록에 없는 scope는 이름을 그대로 보인다
const SCOPES = {
  openid: "",
  offline_access: "다시 로그인하지 않아도 로그인 상태 유지하기",
};

// client_id가 https 주소인 클라이언트(client_id_metadata)의 읽기, 쓰기 권한. 이 클라이언트는 읽기, 쓰기, 선택 scope,
// offline_access만 요청할 수 있다
const READ = "내 일정과 할 일 보기";
const WRITE = "내 일정과 할 일 만들기, 바꾸기, 지우기";

// 선택 scope(CLIENT_ID_METADATA_OPT_IN_SCOPES)별 설명. 목록에 없는 scope는 이름을 그대로 보인다
const OPT_IN = {};

// table에 적힌 scope의 설명, 없으면 scope 이름. 객체가 상속한 프로퍼티(constructor 등)는 적힌 것으로 보지 않는다
const describe = (table, scope) => (Object.hasOwn(table, scope) ? table[scope] : scope);

// client_id가 https 주소인 클라이언트의 안내
const UNVERIFIED = "확인되지 않은 앱입니다.";
const DECLARED_NAME = (name) => ` 앱이 밝힌 이름은 ‘${name}’입니다.`;
const LOOPBACK = "이 기기에서 실행 중인 앱이 로그인 결과를 받습니다. 직접 실행한 앱이 아니면 취소하세요.";
const NEW_DOMAIN = "최근 등록된 도메인의 앱입니다.";

const item = (...nodes) => {
  const li = document.createElement("li");
  li.append(...nodes);
  return li;
};
const strong = (text) => Object.assign(document.createElement("strong"), { textContent: text });

// 이름 뒤에 붙는 주격 조사. 한글로 끝나지 않으면 받침을 알 수 없어 "이(가)"를 붙인다
function subject(name) {
  const code = name.charCodeAt(name.length - 1) - 0xac00;
  if (code < 0 || code > 11171) return `${name}이(가)`;
  return code % 28 ? `${name}이` : `${name}가`;
}

// client_id가 https 주소인 클라이언트의 안내, 권한, 이동할 주소를 보인다. 이름을 보여 주지 않는 클라이언트는 client_id의 호스트로 부른다
function showMetadataClient(body, meta) {
  const warnings = [];
  if (!meta.trusted) warnings.push(item(strong(UNVERIFIED), meta.declared_name ? DECLARED_NAME(meta.declared_name) : ""));
  if (meta.loopback_redirect) warnings.push(item(LOOPBACK));
  if (meta.new_domain === "yes") warnings.push(item(NEW_DOMAIN));
  document.getElementById("warnings").replaceChildren(...warnings);
  const scopes = [];
  if (meta.read_requested) scopes.push(READ);
  if (body.requested_scope.includes("offline_access")) scopes.push(SCOPES.offline_access);
  document.getElementById("scopes").replaceChildren(...scopes.map((text) => item(text)));
  document.getElementById("write-label").textContent = WRITE;
  document.getElementById("write-option").hidden = !meta.write_requested;
  const optIn = (meta.opt_in_requested ?? []).map((scope) => {
    const input = Object.assign(document.createElement("input"), { type: "checkbox", value: scope });
    const label = Object.assign(document.createElement("label"), { className: "option" });
    label.append(input, Object.assign(document.createElement("span"), { textContent: describe(OPT_IN, scope) }));
    return label;
  });
  optInOptions.replaceChildren(...optIn);
  document.getElementById("redirect-host").textContent = meta.redirect_host;
  document.getElementById("redirect").hidden = false;
  // 읽기를 요청하지 않았으면 쓰기나 선택 권한을 켜야 줄 권한이 생긴다. 줄 권한 없이 계속하면 인가 서비스가 거부한다
  const updateAccept = () =>
    (accept.disabled = !meta.read_requested && !(meta.write_requested && write.checked) && checkedOptIn().length === 0);
  write.addEventListener("change", updateAccept);
  optInOptions.addEventListener("change", updateAccept);
  updateAccept();
  return meta.trusted ? body.client_name : meta.client_id_host;
}

async function start() {
  const res = await call(`${AUTH_URL}/consent/request?consent_challenge=${encodeURIComponent(challenge ?? "")}`);
  if (res.status !== 200) return showError(res);
  const meta = res.body.client_id_metadata;
  let name = res.body.client_name || res.body.client_id;
  if (meta) {
    name = showMetadataClient(res.body, meta);
  } else {
    const scopes = res.body.requested_scope.map((scope) => describe(SCOPES, scope)).filter((text) => text);
    document.getElementById("scopes").replaceChildren(item(ACCOUNT), ...scopes.map((text) => item(text)));
  }
  document.getElementById("title").textContent = `${name}에 로그인`;
  document.getElementById("description").textContent = `내 계정으로 ${name}에 로그인합니다. ${subject(name)} 다음을 할 수 있습니다.`;
  request.hidden = false;
  accept.focus();
}

// 켠 선택 권한의 scope 이름
const checkedOptIn = () => [...optInOptions.querySelectorAll("input:checked")].map((input) => input.value);

// docs:consent:start
// 수락(계속하기) 또는 거부(취소)를 보내고, 응답의 redirect_to로 브라우저를 보낸다. write는 쓰기 권한을 켰는지(꺼져 있으면 false),
// opt_in은 켠 선택 권한의 scope 이름이다(없으면 빈 목록)
async function decide(accept) {
  const body = { consent_challenge: challenge, accept, write: write.checked, opt_in: checkedOptIn() };
  const res = await call(`${AUTH_URL}/consent`, { method: "POST", body });
  if (res.status !== 200) return showError(res);
  go(res.body.redirect_to);
}
// docs:consent:end

accept.addEventListener("click", () => decide(true));
document.getElementById("deny").addEventListener("click", () => decide(false));

start();
