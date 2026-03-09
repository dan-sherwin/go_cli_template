package app

import (
	"github.com/alecthomas/kong"
	"scm.dev.dsherwin.net/dsherwin/go_cli_template/internal/foo"
)

type (
	Commands struct {
		BuildInfoCommandDef
		foo.FooCommandDef
	}
)

func postParseProcessing(_ *kong.Context, _ *CLIConfig) {
}
