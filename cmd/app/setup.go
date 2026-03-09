package app

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/dan-sherwin/go-app-settings"
	"github.com/dan-sherwin/go-utilities"
	"scm.dev.dsherwin.net/dsherwin/go_cli_template/cmd/app/consts"
	"scm.dev.dsherwin.net/dsherwin/go_cli_template/internal/foo"
)

func init() {
	// Logging level setting
	app_settings.RegisterSetting(&app_settings.Setting{
		SetFunc: func(s string) error {
			if s == "" {
				return fmt.Errorf("log level cannot be empty")
			}
			LoggingLevel = s
			initLogger()
			return nil
		},
		GetFunc:     func() string { return LoggingLevel },
		Name:        "log_level",
		Description: "Logging level (debug|info|warn|error)",
	})
}

func Setup() {
	setWorkingDir()
	slog.Debug("working directory set")

	// Check if help or completions are requested to avoid creating settings DB
	skipSettings := false
	for _, arg := range os.Args {
		if arg == "-h" || arg == "--help" || arg == "--help-long" || arg == "--help-short" || arg == "completionscript" {
			skipSettings = true
			break
		}
	}

	if skipSettings {
		// Just populate vars from registered settings defaults without opening/creating the DB file
		for k, v := range app_settings.SettingsVars() {
			vars[k] = v
		}
	} else {
		if err := app_settings.Setup(consts.APPNAME+".db", app_settings.SettingsOptions{
			KongVars: &vars,
		}); err != nil {
			slog.Error("Failed to setup settings", slog.String("error", err.Error()))
			os.Exit(1)
		}
	}
	utilities.MergeInto(vars, foo.CommandVars())
	processCLI()
	LoggingLevel = cliConfig.Logging.Level
	initLogger()
	slog.Info("build info", slog.String("version", consts.Version), slog.String("commit", consts.Commit), slog.String("buildDate", consts.BuildDate))
}

func setWorkingDir() {
	ex, err := os.Executable()
	if err != nil {
		slog.Error("cannot resolve executable path", slog.String("error", err.Error()))
		os.Exit(1)
	}
	exPath := filepath.Dir(ex)
	if err := os.Chdir(exPath); err != nil {
		slog.Error("chdir failed", slog.String("path", exPath), slog.String("error", err.Error()))
		os.Exit(1)
	}
}
