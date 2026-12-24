package hydranames

// OfflineAccess는 리프레시 토큰을 요청하는 scope의 표준 이름이다(OpenID Connect Core 11절).
const OfflineAccess = "offline_access"

// Offline은 리프레시 토큰을 요청하는 scope의 Hydra 전용 이름이다. Hydra는 OfflineAccess와 똑같이 다룬다.
const Offline = "offline"

// RefreshScopes는 리프레시 토큰을 요청하는 scope다. Hydra는 허용한 scope에 이 중 하나가 있을 때만 리프레시 토큰을 발급한다.
var RefreshScopes = []string{OfflineAccess, Offline}
