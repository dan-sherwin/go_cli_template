package main

import (
	"log/slog"
	"os"

	"scm.dev.dsherwin.net/dsherwin/go_cli_template/cmd/app"
)

func main() {
	app.Setup()
	if err := app.CLICommand.Run(); err != nil {
		slog.Error("Error running command", "error", err)
		os.Exit(1)
	}
}
