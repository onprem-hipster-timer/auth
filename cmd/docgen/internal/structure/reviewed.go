package structure

import (
	"fmt"
	"regexp"
	"strings"
)

// 손으로 쓴 구조 문서와 그 문서를 확인한 구조의 지문을 적는 표시의 이름.
const (
	reviewedPage   = "docs/contribute/structure.md"
	reviewedMarker = "structure-reviewed"
)

var reviewedLine = regexp.MustCompile(`^<!-- structure-reviewed: ([0-9a-f]{12}) -->$`)

// reviewedStamp는 page의 structure-reviewed 값이다. 표시가 없거나, 형식이 다르거나, 둘 이상이면 cur 값을 넣는 방법을 적은 오류다.
func reviewedStamp(page, cur string) (string, error) {
	var found []string
	for line := range strings.Lines(page) {
		if strings.Contains(line, reviewedMarker) {
			found = append(found, strings.TrimSpace(line))
		}
	}
	want := "<!-- " + reviewedMarker + ": " + cur + " -->"
	switch {
	case len(found) == 0:
		return "", fmt.Errorf("%s에 %s 표시가 없다. 그림과 묶음별 설명, README.md의 프로젝트 구조 표를 확인한 뒤 제목 아래에 %s 줄을 넣는다",
			reviewedPage, reviewedMarker, want)
	case len(found) > 1:
		return "", fmt.Errorf("%s에 %s 표시가 %d개 있다. 하나만 남긴다", reviewedPage, reviewedMarker, len(found))
	}
	m := reviewedLine.FindStringSubmatch(found[0])
	if m == nil {
		return "", fmt.Errorf("%s의 %s 표시 형식이 다르다(%s). 그림과 묶음별 설명, README.md의 프로젝트 구조 표를 확인한 뒤 %s로 고친다",
			reviewedPage, reviewedMarker, found[0], want)
	}
	return m[1], nil
}

// CheckReviewed는 page(docs/contribute/structure.md)의 structure-reviewed 값이 pkgs의 지문과 같은지 확인한다. 다르면 고칠 문서와
// 새 값을 적은 오류다. committed(docs/_generated/structure-fingerprint.md)의 입력 줄이 그 값의 입력이면 바뀐 줄도 적는다.
func CheckReviewed(page, committed string, pkgs []Package) error {
	cur := Inputs(pkgs)
	fp := Fingerprint(cur)
	stamp, err := reviewedStamp(page, fp)
	if err != nil {
		return err
	}
	if stamp == fp {
		return nil
	}
	msg := fmt.Sprintf("저장소 구조가 바뀌었다(패키지 추가·삭제·이동, 묶음 사이 import). %s의 그림과 묶음별 설명, "+
		"README.md의 프로젝트 구조 표를 확인해 고친 뒤 %s 값을 %s로 바꾼다.", reviewedPage, reviewedMarker, fp)
	if old := ParseInputs(committed); len(old) > 0 && Fingerprint(old) == stamp {
		return fmt.Errorf("%s 바뀐 것: %s", msg, strings.Join(changes(old, cur), ", "))
	}
	return fmt.Errorf("%s 바뀐 것은 docs/_generated/structure-fingerprint.md의 diff에서 확인한다", msg)
}
