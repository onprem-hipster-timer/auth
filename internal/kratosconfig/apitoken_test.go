package kratosconfig

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
)

var tokenEnv = map[string]string{
	"AUTH_PUBLIC_URL": "https://auth.example.com", "API_TOKEN_AUDIENCE": "app-api", "API_TOKEN_TTL": "5m",
}

// withTokenEnv는 tokenEnv에서 key를 value로 바꾼 값을 설정한다.
func withTokenEnv(t *testing.T, key, value string) {
	t.Helper()
	values := map[string]string{}
	for k, v := range tokenEnv {
		values[k] = v
	}
	values[key] = value
	setEnv(t, values)
}

func TestAPITokenFromEnv(t *testing.T) {
	t.Run("API_TOKEN_AUDIENCE가 비어 있으면 다른 값과 관계없이 빈 APIToken을 반환한다", func(t *testing.T) {
		withTokenEnv(t, "API_TOKEN_AUDIENCE", "")
		t.Setenv("API_TOKEN_TTL", "x")
		token, err := APITokenFromEnv()
		if err != nil || token != (APIToken{}) {
			t.Fatalf("%+v %v", token, err)
		}
	})
	t.Run("iss는 AUTH_PUBLIC_URL 뒤에 /를 붙인 값이고 aud와 유효 시간을 읽는다", func(t *testing.T) {
		setEnv(t, tokenEnv)
		want := APIToken{Issuer: "https://auth.example.com/", Audience: "app-api", TTL: 5 * time.Minute}
		if token, err := APITokenFromEnv(); err != nil || token != want {
			t.Fatalf("%+v %v", token, err)
		}
	})
	for value, want := range map[string]time.Duration{"90s": 90 * time.Second, "1h30m": 90 * time.Minute, "1.5m": 90 * time.Second} {
		t.Run("API_TOKEN_TTL "+value+"는 "+want.String()+"이다", func(t *testing.T) {
			withTokenEnv(t, "API_TOKEN_TTL", value)
			if token, err := APITokenFromEnv(); err != nil || token.TTL != want {
				t.Fatalf("%+v %v", token, err)
			}
		})
	}
	t.Run("API_TOKEN_TTL이 비어 있으면 10분이다", func(t *testing.T) {
		withTokenEnv(t, "API_TOKEN_TTL", "")
		if token, err := APITokenFromEnv(); err != nil || token.TTL != 10*time.Minute {
			t.Fatalf("%+v %v", token, err)
		}
	})
	for _, c := range []struct{ name, key, value, mention string }{
		{"AUTH_PUBLIC_URL이 비어 있으면", "AUTH_PUBLIC_URL", "", "AUTH_PUBLIC_URL"},
		{"유효 시간이 0이면", "API_TOKEN_TTL", "0s", "API_TOKEN_TTL"},
		{"유효 시간이 음수이면", "API_TOKEN_TTL", "-5m", "API_TOKEN_TTL"},
		{"유효 시간이 1초의 정수배가 아니면", "API_TOKEN_TTL", "1500ms", "API_TOKEN_TTL"},
		{"유효 시간을 해석할 수 없으면", "API_TOKEN_TTL", "10", "API_TOKEN_TTL"},
		{"aud가 UTF-8 문자열이 아니면", "API_TOKEN_AUDIENCE", "app\xff", "API_TOKEN_AUDIENCE"},
	} {
		t.Run(c.name+" 변수 이름이 담긴 오류를 반환한다", func(t *testing.T) {
			withTokenEnv(t, c.key, c.value)
			if _, err := APITokenFromEnv(); err == nil || !strings.Contains(err.Error(), c.mention) {
				t.Fatalf("오류 %v", err)
			}
		})
	}
}

// template은 Render 결과의 session.whoami.tokenizer.templates.api다.
func template(t *testing.T, out []byte) map[string]any {
	t.Helper()
	var config struct {
		Session struct {
			Whoami struct {
				Tokenizer struct {
					Templates map[string]map[string]any `json:"templates"`
				} `json:"tokenizer"`
			} `json:"whoami"`
		} `json:"session"`
	}
	if err := json.Unmarshal(out, &config); err != nil {
		t.Fatal(err)
	}
	templates := config.Session.Whoami.Tokenizer.Templates
	if len(templates) != 1 || templates["api"] == nil {
		t.Fatalf("template %v", templates)
	}
	return templates["api"]
}

func TestRenderAPIToken(t *testing.T) {
	token := APIToken{Issuer: "https://auth.example.com/", Audience: "app-api", TTL: 90 * time.Second}
	t.Run("aud가 있으면 Hydra 관리 API의 키 세트로 서명하는 template api를 추가한다", func(t *testing.T) {
		out, err := Render(Hooks{}, token)
		if err != nil {
			t.Fatal(err)
		}
		tpl := template(t, out)
		mapper, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(tpl["claims_mapper_url"].(string), "base64://"))
		want, _ := ClaimsMapper(token)
		if len(tpl) != 3 || tpl["ttl"] != "90s" || tpl["jwks_url"] != "http://127.0.0.1:4445/admin/keys/app.api-token" ||
			!strings.HasPrefix(tpl["claims_mapper_url"].(string), "base64://") || err != nil || string(mapper) != want {
			t.Fatalf("template %v, mapper %s", tpl, mapper)
		}
	})
	t.Run("훅과 함께 설정하면 두 설정을 모두 담는다", func(t *testing.T) {
		out, err := Render(Hooks{URL: "http://app/hooks", Authorization: "Bearer k", SchemaID: "guest"}, token)
		if err != nil {
			t.Fatal(err)
		}
		template(t, out)
		if !strings.Contains(string(out), `"selfservice"`) {
			t.Fatalf("훅 설정이 없음: %s", out)
		}
	})
	t.Run("유효 시간이 1초의 정수배인 양수가 아니면 오류를 반환한다", func(t *testing.T) {
		for _, ttl := range []time.Duration{0, -time.Second, 1500 * time.Millisecond} {
			if _, err := Render(Hooks{}, APIToken{Issuer: "https://a/", Audience: "x", TTL: ttl}); err == nil {
				t.Fatalf("%v에 오류 없음", ttl)
			}
		}
	})
}

func TestClaimsMapper(t *testing.T) {
	plain, err := ClaimsMapper(APIToken{Issuer: "https://auth.example.com/", Audience: "app-api"})
	if err != nil {
		t.Fatal(err)
	}
	t.Run("iss와 aud를 첫 줄의 settings에 넣고 claims에 설정한다", func(t *testing.T) {
		first, _, _ := strings.Cut(plain, "\n")
		if first != `local settings = {"aud":"app-api","iss":"https://auth.example.com/"};` ||
			!strings.Contains(plain, "iss: settings.iss,\n    aud: settings.aud,\n    schema_id: identity.schema_id,") {
			t.Fatalf("mapper:\n%s", plain)
		}
	})
	t.Run("email은 traits.email이 있을 때만 넣고 email_verified는 그 주소가 인증되었는지다", func(t *testing.T) {
		if !strings.Contains(plain, "[if email != null then 'email' else null]: email,") ||
			!strings.Contains(plain, "a.via == 'email' && a.verified && email != null && std.asciiLower(a.value) == std.asciiLower(email)") {
			t.Fatalf("mapper:\n%s", plain)
		}
	})
	for _, value := range []string{
		`app"api`, `app\api`, "app'api", "app\napi", `"}; local x = error 'x'; //`, "|||\napi\n|||", "앱 <&>  ",
	} {
		t.Run("aud "+strings.ReplaceAll(value, "\n", `\n`)+"는 첫 줄의 JSON 문자열로만 들어가고 나머지 내용은 바뀌지 않는다", func(t *testing.T) {
			mapper, err := ClaimsMapper(APIToken{Issuer: "https://auth.example.com/" + value, Audience: value})
			if err != nil {
				t.Fatal(err)
			}
			first, rest, _ := strings.Cut(mapper, "\n")
			_, plainRest, _ := strings.Cut(plain, "\n")
			literal, ok := strings.CutPrefix(first, "local settings = ")
			literal, ok2 := strings.CutSuffix(literal, ";")
			var settings map[string]string
			if !ok || !ok2 || rest != plainRest || json.Unmarshal([]byte(literal), &settings) != nil ||
				settings["aud"] != value || settings["iss"] != "https://auth.example.com/"+value || len(settings) != 2 {
				t.Fatalf("mapper:\n%s", mapper)
			}
		})
	}
}

func TestSigningKeySetInDeploy(t *testing.T) {
	read := func(path string) string {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	t.Run("deploy/hydra/hydra.yml은 키 세트를 Hydra의 JWKS에 게시한다", func(t *testing.T) {
		if !strings.Contains(read("../../deploy/hydra/hydra.yml"), "    broadcast_keys:\n      - hydra.openid.id-token\n      - hydra.jwt.access-token\n      - "+SigningKeySet+"\n") {
			t.Fatal("broadcast_keys에 키 세트가 없음")
		}
	})
	t.Run("deploy/hydra/hydra.yml은 API 토큰의 iss, aud 외 클레임 이름을 순서대로 액세스 토큰의 최상위 클레임으로 허용한다", func(t *testing.T) {
		_, block, _ := strings.Cut(claimsMapper, "  claims: {\n")
		block, _, _ = strings.Cut(block, "\n  },")
		want := "oauth2:\n  allowed_top_level_claims:\n"
		for _, line := range strings.Split(block, "\n") {
			name, _, _ := strings.Cut(strings.TrimSpace(line), ":")
			if conditional, ok := strings.CutPrefix(name, "[if "); ok {
				_, name, _ = strings.Cut(conditional, "then '")
				name, _, _ = strings.Cut(name, "'")
			}
			if name != "iss" && name != "aud" {
				want += "    - " + name + "\n"
			}
		}
		if !strings.Contains(want, "    - schema_id\n    - email\n") || !strings.Contains(read("../../deploy/hydra/hydra.yml"), want) {
			t.Fatalf("hydra.yml에 다음 목록이 없음:\n%s", want)
		}
	})
	t.Run("deploy/compose.yaml의 hydra-keys는 키 세트에 ES256 키가 없을 때만 생성한다", func(t *testing.T) {
		compose := read("../../deploy/compose.yaml")
		if !strings.Contains(compose, "hydra get jwk "+SigningKeySet+" --public --format json 2>/dev/null | grep -q '\"alg\":\"ES256\"'") ||
			!strings.Contains(compose, "hydra create jwk "+SigningKeySet+" --alg ES256 --use sig") {
			t.Fatal("hydra-keys 명령이 다름")
		}
	})
}
