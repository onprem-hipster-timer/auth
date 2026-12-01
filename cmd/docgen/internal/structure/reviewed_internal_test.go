package structure

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// page는 structure-reviewed 줄 lines를 제목 아래에 둔 구조 문서다.
func page(lines ...string) string {
	out := "# 저장소 구조\n\n"
	for _, l := range lines {
		out += l + "\n\n"
	}
	return out + "## 한눈에 보기\n"
}

func TestCheckReviewed(t *testing.T) {
	fp := Fingerprint(Inputs(fakePackages))
	committed := FingerprintDoc(fakePackages)
	changed := append(withPackages("internal/apierror"),
		Package{Path: "internal/extproc/internal/frame", Imports: []string{"internal/consent"}})
	newFP := Fingerprint(Inputs(changed))
	t.Run("값이 현재 구조의 지문과 같으면 통과한다", func(t *testing.T) {
		require.NoError(t, CheckReviewed(page("<!-- structure-reviewed: "+fp+" -->"), committed, fakePackages))
	})
	t.Run("구조가 바뀌면 고칠 문서와 새 값, 더하고 뺀 패키지와 묶음 사이 import를 적는다", func(t *testing.T) {
		err := CheckReviewed(page("<!-- structure-reviewed: "+fp+" -->"), committed, changed)
		require.EqualError(t, err, "저장소 구조가 바뀌었다(패키지 추가·삭제·이동, 묶음 사이 import). docs/contribute/structure.md의 그림과 묶음별 설명, "+
			"README.md의 프로젝트 구조 표를 확인해 고친 뒤 structure-reviewed 값을 "+newFP+"로 바꾼다. "+
			"바뀐 것: + import internal/extproc → internal/consent, + internal/extproc/internal/frame, "+
			"- internal/apierror")
	})
	t.Run("생성 파일이 이미 새 구조로 바뀌었으면 바뀐 것은 생성 파일의 diff에서 보라고 적는다", func(t *testing.T) {
		err := CheckReviewed(page("<!-- structure-reviewed: "+fp+" -->"), FingerprintDoc(changed), changed)
		require.ErrorContains(t, err, "값을 "+newFP+"로 바꾼다. 바뀐 것은 docs/_generated/structure-fingerprint.md의 diff에서 확인한다")
	})
	t.Run("값이 아무 구조의 지문도 아니면 바뀐 것은 생성 파일의 diff에서 보라고 적는다", func(t *testing.T) {
		err := CheckReviewed(page("<!-- structure-reviewed: 000000000000 -->"), committed, fakePackages)
		require.ErrorContains(t, err, "값을 "+fp+"로 바꾼다. 바뀐 것은 docs/_generated/structure-fingerprint.md의 diff에서 확인한다")
	})
	t.Run("표시가 없으면 넣을 줄을 적은 오류다", func(t *testing.T) {
		err := CheckReviewed(page(), committed, fakePackages)
		require.EqualError(t, err, "docs/contribute/structure.md에 structure-reviewed 표시가 없다. 그림과 묶음별 설명, README.md의 프로젝트 구조 표를 "+
			"확인한 뒤 제목 아래에 <!-- structure-reviewed: "+fp+" --> 줄을 넣는다")
	})
	t.Run("표시의 형식이 다르면 그 줄과 맞는 형식을 적은 오류다", func(t *testing.T) {
		for _, line := range []string{
			"<!-- structure-reviewed: " + fp[:8] + " -->",
			"<!-- structure-reviewed: " + fp + "-->",
			"<!-- structure-reviewed " + fp + " -->",
			"<!-- structure-reviewed: " + "GGGGGGGGGGGG" + " -->",
		} {
			err := CheckReviewed(page(line), committed, fakePackages)
			require.EqualError(t, err, "docs/contribute/structure.md의 structure-reviewed 표시 형식이 다르다("+line+"). 그림과 묶음별 설명, "+
				"README.md의 프로젝트 구조 표를 확인한 뒤 <!-- structure-reviewed: "+fp+" -->로 고친다", line)
		}
	})
	t.Run("표시가 둘 이상이면 하나만 남기라는 오류다", func(t *testing.T) {
		line := "<!-- structure-reviewed: " + fp + " -->"
		err := CheckReviewed(page(line, line), committed, fakePackages)
		require.EqualError(t, err, "docs/contribute/structure.md에 structure-reviewed 표시가 2개 있다. 하나만 남긴다")
	})
}
