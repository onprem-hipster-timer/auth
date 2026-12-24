// 화면들이 함께 쓰는 auth 요청과 알림 표시
import { AUTH_URL } from "./config.js";

const SELF_SERVICE = `${AUTH_URL}/identity/self-service`;

// docs:call:start
// auth에 JSON으로 요청하고 상태 코드, 본문, Retry-After 값을 돌려준다. 쿠키를 함께 주고받는다
export async function call(url, { method = "GET", body } = {}) {
  let response;
  try {
    response = await fetch(url, {
      method,
      credentials: "include",
      headers: body ? { Accept: "application/json", "Content-Type": "application/json" } : { Accept: "application/json" },
      body: body && JSON.stringify(body),
    });
  } catch {
    return { status: 0, body: {} };
  }
  const json = await response.json().catch(() => ({}));
  return { status: response.status, body: json, retryAfter: response.headers.get("Retry-After") };
}
// docs:call:end

// docs:flow:start
// 주소에 ?flow=가 있으면 그 플로우를 읽고, 없거나 읽을 수 없으면 params로 새 플로우를 만든다
export async function loadFlow(name, params = {}) {
  const id = new URLSearchParams(location.search).get("flow");
  if (id) {
    const res = await getFlow(name, id);
    if (res.status === 200) return res;
  }
  return call(`${SELF_SERVICE}/${name}/browser?${query(params)}`);
}

// id로 플로우를 읽는다
export function getFlow(name, id) {
  return call(`${SELF_SERVICE}/${name}/flows?id=${encodeURIComponent(id)}`);
}

// 플로우의 ui.action에 값과 그 플로우의 csrf_token을 제출한다
export function submit(flow, values) {
  const csrf = flow.ui.nodes.find((node) => node.attributes.name === "csrf_token");
  return call(flow.ui.action, { method: "POST", body: { ...values, csrf_token: csrf.attributes.value } });
}
// docs:flow:end

// docs:settle:start
// 제출 응답 중 화면마다 같은 것을 처리한다. 이동할 주소가 오면 이동하고, 플로우 본문이 오면 메시지를 보이고 그 플로우를 돌려준다.
// 플로우가 만료되었으면 restart로 새 플로우를 만들고, 그 밖의 거절은 오류를 보인다. 플로우 본문이 아니면 null을 돌려준다
export async function settle(res, restart) {
  if (res.status === 422 && res.body.error?.id === "browser_location_change_required") {
    go(res.body.redirect_browser_to);
  } else if (res.status === 410 || res.body.error?.id === "self_service_flow_expired") {
    await restart();
    show("시간이 지나 처음부터 다시 시작합니다. 다시 입력하세요.", "error");
  } else if (res.body.ui) {
    showMessages(res.body);
    return res.body;
  } else {
    showError(res);
  }
  return null;
}
// docs:settle:end

// auth가 응답으로 준 주소로 브라우저를 보낸다. http, https 주소만 따른다
export function go(url) {
  const target = new URL(url);
  if (target.protocol === "https:" || target.protocol === "http:") location.assign(target);
}

// 이 화면들 중 하나의 주소를 만든다
export function screen(page, params) {
  return `${page}?${query(params)}`;
}

// 값이 없는 매개변수를 뺀 쿼리 문자열
function query(params) {
  return new URLSearchParams(Object.entries(params).filter(([, value]) => value));
}

// 브라우저의 Kratos 세션을 끝낸다
export async function logout() {
  const res = await call(`${SELF_SERVICE}/logout/browser`);
  if (res.status === 200) await call(res.body.logout_url);
}

// 알림 영역(aria-live)에 글을 보인다. kind가 "error"이면 오류로 보인다
export function show(text, kind = "info") {
  const notice = document.getElementById("notice");
  notice.textContent = text;
  notice.className = kind;
}

// Kratos 메시지 id별 문구. 목록에 없는 메시지는 Kratos의 문구를 그대로 보인다
const MESSAGES = {
  1010003: "계속하려면 다시 로그인하세요.",
  1050001: "변경 내용을 저장했습니다.",
  1060001: "본인 확인을 마쳤습니다. 새 비밀번호를 입력하세요.",
  1060003: "메일로 복구 코드를 보냈습니다. 받은 코드를 입력하세요.",
  1080002: "이메일을 인증했습니다.",
  1080003: "메일로 인증 코드를 보냈습니다. 받은 코드를 입력하세요.",
  4000002: "빈 칸을 모두 입력하세요.",
  4000005: "이 비밀번호는 쓸 수 없습니다. 다른 비밀번호를 입력하세요.",
  4000006: "이메일 또는 비밀번호가 맞지 않습니다.",
  4000007: "이미 가입한 이메일입니다.",
  4000031: "이메일과 비슷한 비밀번호는 쓸 수 없습니다.",
  4000032: "비밀번호는 8자 이상이어야 합니다.",
  4000033: "비밀번호가 너무 깁니다.",
  4000034: "유출된 적이 있는 비밀번호입니다. 다른 비밀번호를 입력하세요.",
  4060006: "코드가 맞지 않거나 이미 쓴 코드입니다.",
  4070006: "코드가 맞지 않거나 이미 쓴 코드입니다.",
};

// docs:messages:start
// 플로우의 메시지(ui.messages와 입력 칸마다의 messages)를 알림 영역에 보인다. 오류가 하나라도 있으면 오류로 보인다
export function showMessages(flow) {
  const messages = [...(flow.ui.messages ?? []), ...flow.ui.nodes.flatMap((node) => node.messages)];
  const text = messages.map((message) => MESSAGES[message.id] ?? message.text).join("\n");
  show(text, messages.some((message) => message.type === "error") ? "error" : "info");
}
// docs:messages:end

// auth의 오류 id별 문구
const ERRORS = {
  // policy 서비스
  invalid_identifier: "이메일은 영문, 숫자, 기호로만 입력하세요.",
  address_not_accepted: "이 주소로는 메일을 보낼 수 없습니다. 다른 주소를 입력하세요.",
  settings_require_email_recovery: "비밀번호를 바꾸려면 먼저 메일로 받은 코드로 본인을 확인하세요.",
  // Kratos
  session_already_available: "이미 로그인되어 있습니다.",
  session_inactive: "비밀번호를 바꾸려면 먼저 비밀번호 찾기에서 본인을 확인하세요.",
  session_refresh_required: "다시 로그인한 뒤 시도하세요.",
  security_csrf_violation: "화면을 새로 고친 뒤 다시 시도하세요.",
  // 인가 서비스
  consent_forbidden: "요청한 계정으로 로그인되어 있지 않습니다. 앱에서 다시 로그인하세요.",
  invalid_consent_challenge: "요청이 만료되었습니다. 앱에서 다시 시작하세요.",
  invalid_logout_challenge: "로그아웃 요청이 끝났습니다. 앱에서 다시 로그아웃해 주세요.",
};

// docs:errors:start
// 플로우 본문이 아닌 응답(요청 제한, policy 서비스의 거절, Kratos의 오류)을 알림 영역에 보인다. texts는 이 화면에서만 다르게
// 보일 오류 id별 문구다
export function showError(res, texts = {}) {
  if (res.status === 429) {
    const seconds = res.retryAfter ?? res.body.retry_after;
    show(`요청이 너무 많습니다. ${seconds}초 뒤에 다시 시도하세요.`, "error");
  } else if (res.status === 0 || res.status >= 500) {
    show("지금은 연결할 수 없습니다. 잠시 뒤에 다시 시도하세요.", "error");
  } else {
    show(texts[res.body.error?.id] ?? ERRORS[res.body.error?.id] ?? "요청을 처리하지 못했습니다. 화면을 새로 고친 뒤 다시 시도하세요.", "error");
  }
}
// docs:errors:end
