package screenstest

import (
	"maps"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"sigs.k8s.io/yaml"
)

// envLines는 env 파일 content의 이름 → 값이다. 주석과 빈 줄은 건너뛴다.
func envLines(content string) map[string]string {
	out := map[string]string{}
	for line := range strings.Lines(content) {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		name, value, _ := strings.Cut(line, "=")
		out[name] = value
	}
	return out
}

// screenUIURLs는 화면 주소 설정마다 그 주소가 가리키는 예시 화면 파일이다.
var screenUIURLs = map[string]string{
	"KRATOS_LOGIN_UI_URL":        "login.html",
	"KRATOS_REGISTRATION_UI_URL": "registration.html",
	"KRATOS_VERIFICATION_UI_URL": "verification.html",
	"KRATOS_RECOVERY_UI_URL":     "recovery.html",
	"KRATOS_SETTINGS_UI_URL":     "settings.html",
	"KRATOS_ERROR_UI_URL":        "error.html",
	"CONSENT_UI_URL":             "consent.html",
}

func TestServeSettings(t *testing.T) {
	settings := envLines(readScreen(t, "serve/screens.env.example"))
	deployEnv, err := os.ReadFile("../../deploy/env.example")
	require.NoError(t, err)
	operator := envLines(string(deployEnv))
	t.Run("예시 설정은 화면 주소 일곱 개와 CORS_ALLOWED_ORIGINS만 담는다", func(t *testing.T) {
		want := []string{"CORS_ALLOWED_ORIGINS"}
		for name := range screenUIURLs {
			want = append(want, name)
		}
		require.ElementsMatch(t, want, slices.Collect(maps.Keys(settings)))
	})
	t.Run("예시 설정의 이름은 모두 deploy/env.example에 있는 설정이다", func(t *testing.T) {
		for name := range settings {
			_, ok := operator[name]
			assert.True(t, ok, "deploy/env.example에 %s가 없음", name)
		}
	})
	origin := settings["CORS_ALLOWED_ORIGINS"]
	for name, file := range screenUIURLs {
		t.Run(name+"는 CORS_ALLOWED_ORIGINS 출처의 /auth/"+file+"이고 그 화면 파일이 있다", func(t *testing.T) {
			u, err := url.Parse(settings[name])
			require.NoError(t, err)
			require.Equal(t, origin, u.Scheme+"://"+u.Host)
			require.Equal(t, "/auth/"+file, u.Path)
			require.FileExists(t, filepath.Join(screensDir, file))
		})
	}
}

// serveComponent는 serve/kustomization.yaml에서 테스트가 보는 필드다.
type serveComponent struct {
	ConfigMapGenerator []struct {
		Name  string   `json:"name"`
		Files []string `json:"files"`
	} `json:"configMapGenerator"`
}

func TestServeCompose(t *testing.T) {
	var compose struct {
		Name     string `json:"name"`
		Services map[string]struct {
			Volumes []string `json:"volumes"`
		} `json:"services"`
	}
	content := readScreen(t, "serve/compose.yaml")
	require.NoError(t, yaml.Unmarshal([]byte(content), &compose))
	t.Run("Compose 구성은 이 디렉터리의 .env에서 SCREENS_LISTEN을 읽고 env.example은 그 값만 담는다", func(t *testing.T) {
		require.Contains(t, content, "${SCREENS_LISTEN:?")
		require.Equal(t, []string{"SCREENS_LISTEN"}, slices.Collect(maps.Keys(envLines(readScreen(t, "serve/env.example")))))
	})
	t.Run("Compose 구성은 auth와 다른 프로젝트 이름을 쓴다", func(t *testing.T) {
		require.Equal(t, "auth-screens", compose.Name)
	})
	t.Run("Compose 구성은 auth의 Compose 파일 없이 이 디렉터리를 기준으로 파일을 연결한다", func(t *testing.T) {
		require.Len(t, compose.Services, 1)
		for _, v := range compose.Services["screens"].Volumes {
			require.True(t, strings.HasPrefix(v, "./nginx.conf:") || strings.HasPrefix(v, "./html:"), v)
		}
	})
}

func TestServeFiles(t *testing.T) {
	var component serveComponent
	require.NoError(t, yaml.Unmarshal([]byte(readScreen(t, "serve/kustomization.yaml")), &component))
	entries, err := os.ReadDir(screensDir)
	require.NoError(t, err)
	var want []string
	for _, e := range entries {
		if ext := path.Ext(e.Name()); !e.IsDir() && (ext == ".html" || ext == ".js" || ext == ".css") {
			want = append(want, "html/"+e.Name())
		}
	}
	t.Run("Kubernetes 구성은 예시 화면의 html, js, css 파일을 모두 ConfigMap에 담는다", func(t *testing.T) {
		for _, g := range component.ConfigMapGenerator {
			if g.Name == "screens-files" {
				require.ElementsMatch(t, want, g.Files)
				return
			}
		}
		require.Fail(t, "screens-files ConfigMap이 없음")
	})
}

func TestServeImage(t *testing.T) {
	var compose struct {
		Services map[string]struct {
			Image string `json:"image"`
		} `json:"services"`
	}
	require.NoError(t, yaml.Unmarshal([]byte(readScreen(t, "serve/compose.yaml")), &compose))
	var deployment struct {
		Spec struct {
			RevisionHistoryLimit *int `json:"revisionHistoryLimit"`
			Template             struct {
				Spec struct {
					Containers []struct {
						Image string `json:"image"`
					} `json:"containers"`
				} `json:"spec"`
			} `json:"template"`
		} `json:"spec"`
	}
	require.NoError(t, yaml.Unmarshal([]byte(readScreen(t, "serve/deployment.yaml")), &deployment))
	t.Run("Compose와 Kubernetes의 화면 웹 서버는 같은 이미지다", func(t *testing.T) {
		require.Len(t, deployment.Spec.Template.Spec.Containers, 1)
		require.NotEmpty(t, compose.Services["screens"].Image)
		require.Equal(t, compose.Services["screens"].Image, deployment.Spec.Template.Spec.Containers[0].Image)
	})
	t.Run("Kubernetes의 화면 웹 서버는 이전 ReplicaSet을 남기지 않는다", func(t *testing.T) {
		require.NotNil(t, deployment.Spec.RevisionHistoryLimit)
		require.Zero(t, *deployment.Spec.RevisionHistoryLimit)
	})
}
