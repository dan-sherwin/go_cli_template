package app

import (
	"os"

	"scm.dev.dsherwin.net/dsherwin/go_cli_template/cmd/app/consts"

	"github.com/alecthomas/kong"
	"github.com/dan-sherwin/go-app-settings"
	"github.com/willabides/kongplete"
)

type (
	CLIConfig struct {
		app_settings.SettingsDef
		Commands
	}
)

var (
	CLICommand *kong.Context
	cliConfig  CLIConfig
	vars       = kong.Vars{}
)

func processCLI() {
	parser := kong.Must(&cliConfig,
		kong.Name(consts.APPNAME),
		kong.Description(consts.APPNAME+" application"),
		kong.ShortUsageOnError(),
		kong.ConfigureHelp(kong.HelpOptions{
			Compact: true,
			Summary: true,
		}),
		vars,
	)

	kongplete.Complete(parser)
	var err error
	CLICommand, err = parser.Parse(os.Args[1:])
	parser.FatalIfErrorf(err)
	postParseProcessing(CLICommand, &cliConfig)

}
