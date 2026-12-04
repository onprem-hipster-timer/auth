package main

import "github.com/onprem-hipster-timer/auth/cmd/policy/internal/database"

// Kratos와 Hydra의 DSN을 만드는 값(internal/database). composeEnvironment가 DSN을 만들 때 읽는다.
var (
	databaseURL            = database.URL
	databaseOptions        = database.Options
	kratosDatabase         = database.Kratos
	hydraDatabase          = database.Hydra
	kratosDatabaseUser     = database.KratosUser
	kratosDatabasePassword = database.KratosPassword
	hydraDatabaseUser      = database.HydraUser
	hydraDatabasePassword  = database.HydraPassword
)
