package layout

// AdminOperation은 관리 경로가 Kratos 관리 API나 Hydra 관리 API로 전달하는 요청이다. Path는 전달하는 쪽 관리 API의 경로이고
// {id}는 경로의 한 단계(/, ?, %가 없는 1글자 이상)다. Query가 true이면 쿼리 문자열을 허용한다. Hydra가 true이면 Hydra 관리
// API로 전달한다.
type AdminOperation struct {
	Method, Path, Description string
	Query, Hydra              bool
}
