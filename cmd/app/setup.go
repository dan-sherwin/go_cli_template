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
	initLogger()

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
		settingsPath, err := settingsFilePath()
		if err != nil {
			slog.Error("Failed to resolve settings path", slog.String("error", err.Error()))
			os.Exit(1)
		}
		if err := app_settings.Setup(settingsPath, app_settings.SettingsOptions{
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
}

func settingsFilePath() (string, error) {
	configDir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("resolve user config dir: %w", err)
	}
	appConfigDir := filepath.Join(configDir, consts.APPNAME)
	if err := os.MkdirAll(appConfigDir, 0o755); err != nil {
		return "", fmt.Errorf("create config dir %s: %w", appConfigDir, err)
	}
	return filepath.Join(appConfigDir, "settings.db"), nil
}
