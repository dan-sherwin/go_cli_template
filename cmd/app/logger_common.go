package app

import (
	"log/slog"
	"os"
	"os/user"

	"scm.dev.dsherwin.net/dsherwin/go_cli_template/cmd/app/consts"
)

func parseLevel(s string) slog.Level {
	switch s {
	case "debug":
		return slog.LevelDebug
	case "info":
		return slog.LevelInfo
	case "warn":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

func setDefaultLogger(base *slog.Logger) {
	attrs := []any{
		slog.Int("pid", os.Getpid()),
		slog.String("app", consts.APPNAME),
		slog.String("version", consts.Version),
	}
	if currentUser, err := user.Current(); err == nil {
		attrs = append(attrs, slog.String("user", currentUser.Username))
	}
	child := base.With(attrs...)
	slog.SetDefault(child)
}
