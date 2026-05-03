package app

import (
	"github.com/alecthomas/kong"
	"scm.dev.dsherwin.net/dsherwin/go_cli_template/internal/foo"
)

type (
	Commands struct {
		foo.FooCommandDef
		Completions CompletionsCommandDef `cmd:"" name:"autoCompletions" help:"Manage shell completions"`
	}
)

func postParseProcessing(_ *kong.Context, _ *CLIConfig) {
}
