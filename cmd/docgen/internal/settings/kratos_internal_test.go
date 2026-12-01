package settings

import (
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// deployFiles는 env.example과 compose.yaml 내용으로 만든 저장소 루트다.
func deployFiles(example, compose string) fstest.MapFS {
	return fstest.MapFS{
		"deploy/env.example":  {Data: []byte(example)},
		"deploy/compose.yaml": {Data: []byte(compose)},
	}
}

func TestDotenv(t *testing.T) {
	const compose = "services:\n  a:\n    image: ${IMAGE:?IMAGE가 필요함}\n    environment:\n      MODE: ${MODE:-}\n"
	t.Run("주석, 값, Compose 파일의 필수 참조로 행을 만든다", func(t *testing.T) {
		rows, err := Dotenv(deployFiles("# 머리말\n\n# 이미지 이름\nIMAGE=\n# 실행 모드\nMODE=fast\n", compose))
		require.NoError(t, err)
		want := [][]string{
			{"변수", "필수", "기본값", "설명"},
			{"`IMAGE`", "예", "없음", "이미지 이름"},
			{"`MODE`", "아니요", "`fast`", "실행 모드"},
		}
		require.Equal(t, want, rows)
	})
	for _, c := range []struct {
		name, example, compose, mention string
	}{
		{"변수 바로 위에 주석이 없으면 오류다", "# 이미지 이름\nIMAGE=\nMODE=\n", compose, "MODE"},
		{"주석과 변수 사이에 빈 줄이 있으면 오류다", "# 이미지 이름\nIMAGE=\n# 실행 모드\n\nMODE=\n", compose, "MODE"},
		{"Compose 파일이 참조하는 변수가 env.example에 없으면 오류다", "# 이미지 이름\nIMAGE=\n", compose, "MODE"},
		{"env.example의 변수를 Compose 파일이 참조하지 않으면 오류다", "# 이미지 이름\nIMAGE=\n# 실행 모드\nMODE=\n# 남는 값\nEXTRA=\n",
			compose, "EXTRA"},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, err := Dotenv(deployFiles(c.example, c.compose))
			require.Error(t, err)
			require.Contains(t, err.Error(), c.mention)
		})
	}
}

func TestKratosExtra(t *testing.T) {
	t.Run("추가 설정의 base64 값은 모두 번호로 바뀌고 번호마다 풀어 쓴 Jsonnet이 있다", func(t *testing.T) {
		got, err := KratosExtra()
		require.NoError(t, err)
		for _, line := range strings.Split(got, "\n") {
			if strings.Contains(line, base64Prefix) {
				assert.Contains(t, line, base64Prefix+"<Jsonnet ", "base64 값이 그대로 남았다")
			}
		}
		for _, want := range []string{"<Jsonnet 1>", "<Jsonnet 2>", "error 'cancel'", "identity_id"} {
			assert.Contains(t, got, want)
		}
	})
}

func TestKratosExtraBoxes(t *testing.T) {
	t.Run("JSON 상자가 처음이고 JSON이 가리키는 Jsonnet마다 번호 순서로 상자가 하나씩 있다", func(t *testing.T) {
		got, err := KratosExtra()
		require.NoError(t, err)
		titles := regexp.MustCompile(`(?m)^\?\?\? note "([^"]*)"$`).FindAllStringSubmatch(got, -1)
		require.NotEmpty(t, titles)
		require.Equal(t, "Kratos 추가 설정(JSON)", titles[0][1])
		require.True(t, strings.HasPrefix(got, titles[0][0]+"\n\n    ```json\n"), "첫 상자 %q", titles[0][0])
		var referenced []string
		for _, m := range regexp.MustCompile(`<Jsonnet (\d+)>`).FindAllStringSubmatch(got, -1) {
			if !slices.Contains(referenced, m[1]) {
				referenced = append(referenced, m[1])
			}
		}
		var boxes []string
		for _, title := range titles[1:] {
			m := regexp.MustCompile(`^Jsonnet (\d+)\(([^():"]+)\)$`).FindStringSubmatch(title[1])
			require.NotNil(t, m, "상자 제목 %q", title[1])
			boxes = append(boxes, m[1])
		}
		want := []string{"1", "2"}
		require.Equal(t, want, referenced, "JSON이 가리키는 번호")
		require.Equal(t, want, boxes, "상자 번호")
	})
}
