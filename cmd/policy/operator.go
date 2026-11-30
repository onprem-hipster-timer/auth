package main

import (
	"github.com/onprem-hipster-timer/auth/internal/config/hydraconfig"
	"github.com/onprem-hipster-timer/auth/internal/config/kratosconfig"
	"github.com/onprem-hipster-timer/auth/internal/config/operatorenv"
)

// operatorFiles는 운영자가 Kratos, Hydra 설정을 바꾸는 파일이다. deploy/compose.yaml이 deploy/kratos, deploy/hydra를 config
// 컨테이너의 이 디렉터리에 연결하고, kratos, hydra 서비스가 같은 파일을 env_file로 읽는다.
var operatorFiles = struct{ kratos, hydra string }{
	kratos: "/etc/config/kratos/kratos.env",
	hydra:  "/etc/config/hydra/hydra.env",
}

// checkOperatorFiles는 운영자 설정 파일이 Kratos, Hydra 추가 설정(kratos, hydra)이 정하는 설정, deploy/compose.yaml이
// 정하는 설정을 바꾸지 않고, 함께 바꿔야 하는 설정을 함께 같은 값으로 바꾸는지 확인한다(operatorenv.Check).
func checkOperatorFiles(kratos, hydra []byte) error {
	kratosKeys, err := operatorenv.Keys(kratos)
	if err != nil {
		return err
	}
	hydraKeys, err := operatorenv.Keys(hydra)
	if err != nil {
		return err
	}
	err = operatorenv.Check(operatorFiles.kratos, operatorenv.Rules{
		Fixed: kratosKeys, Managed: kratosconfig.ComposeEnvironment, Together: kratosconfig.Together,
	})
	if err != nil {
		return err
	}
	return operatorenv.Check(operatorFiles.hydra, operatorenv.Rules{
		Fixed: hydraKeys, Managed: hydraconfig.ComposeEnvironment,
	})
}
