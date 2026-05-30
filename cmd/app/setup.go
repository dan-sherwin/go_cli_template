package app

import (
	"fmt"
	"os"
	"path/filepath"

	appruntime "github.com/dan-sherwin/go-app-runtime"
	"github.com/dan-sherwin/go-app-settings"
	"github.com/dan-sherwin/go-applog"
	"github.com/dan-sherwin/go-utilities"
	"scm.dev.dsherwin.net/dsherwin/go_cli_template/cmd/app/consts"
	"scm.dev.dsherwin.net/dsherwin/go_cli_template/internal/foo"
)

func init() {
	appruntime.Setup(appruntime.SetupOptions{
		AppName:          consts.APPNAME,
		Version:          consts.Version,
		Commit:           consts.Commit,
		BuildDate:        consts.BuildDate,
		Output:           os.Stderr,
		Verbose:          true,
		DisableDevLogBus: true,
	})
	_ = appruntime.SetLevel(applog.LevelInfo)
}

func Setup() {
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
		appruntime.ConfigureKongVars(&vars)
	} else {
		settingsPath, err := settingsFilePath()
		if err != nil {
			applog.Error("Failed to resolve settings path", applog.String("error", err.Error()))
			os.Exit(1)
		}
		if err := app_settings.Setup(settingsPath, app_settings.SettingsOptions{
			KongVars: &vars,
		}); err != nil {
			applog.Error("Failed to setup settings", applog.String("error", err.Error()))
			os.Exit(1)
		}
		appruntime.ConfigureKongVars(&vars)
	}
	utilities.MergeInto(vars, foo.CommandVars())
	processCLI()
	if err := appruntime.SetLevel(cliConfig.Logging.Level); err != nil {
		applog.Error("Failed to apply logging level", applog.String("level", cliConfig.Logging.Level), applog.String("error", err.Error()))
		os.Exit(1)
	}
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
