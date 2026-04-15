package app

import (
	"os"

	"scm.dev.dsherwin.net/dsherwin/go_cli_template/cmd/app/consts"

	"github.com/alecthomas/kong"
	"github.com/dan-sherwin/go-app-settings"
	"github.com/willabides/kongplete"
)

type (
	LoggingConfig struct {
		Level string `enum:"debug,info,warn,error" default:"${logging_level}" help:"debug, info, warn, error" group:"logging"`
	}
	CLIConfig struct {
		Logging LoggingConfig `embed:"" prefix:"logging."`
		Commands
		Settings           app_settings.SettingsCommand `cmd:"" help:"Settings" group:"App Settings"`
		InstallCompletions kongplete.InstallCompletions `cmd:"" name:"completionscript" help:"Install shell completions (bash|zsh|fish)." hidden:""`
	}
)

var (
	CLICommand *kong.Context
	cliConfig  CLIConfig
	vars       = kong.Vars{}
)

func processCLI() {
	vars["logging_level"] = LoggingLevel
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
