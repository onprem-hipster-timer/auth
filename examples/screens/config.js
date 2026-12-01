// auth의 외부 주소(AUTH_PUBLIC_URL)다. 끝에 슬래시를 붙이지 않는다.
// 화면은 이 주소로만 요청한다. 값을 바꾸면 각 HTML의 Content-Security-Policy에 있는 connect-src도 같은 주소로 바꾼다.
export const AUTH_URL = "http://localhost:8080";
