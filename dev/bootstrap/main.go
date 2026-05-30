// Package main provides a one-shot project renaming helper.
package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"go/parser"
	"go/printer"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"golang.org/x/mod/modfile"
)

// bootstrap is a one-shot project renaming helper.
// Usage examples:
//
//	go run ./dev/bootstrap foo_bar
//	go run ./dev/bootstrap foo_bar -module scm.dev.dsherwin.net/team/foo_bar
//	go run ./dev/bootstrap foo_bar -settings=false
//	go run ./dev/bootstrap foo_bar -dry-run
func main() {
	fs := flag.NewFlagSet(os.Args[0], flag.ContinueOnError)
	fs.SetOutput(os.Stderr)

	flagDryRun := fs.Bool("dry-run", false, "show planned changes without writing")
	flagApp := fs.String("app", "", "runtime app/binary name")
	flagModule := fs.String("module", "", "Go module path")
	flagSettings := fs.Bool("settings", true, "include DB-backed persistent settings support")

	flagArgs, args, err := partitionBootstrapArgs(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		fmt.Fprintln(os.Stderr, "usage: go run ./dev/bootstrap [base_name] [-app app_name] [-module module_path] [-settings=false] [-dry-run]")
		os.Exit(2)
	}
	if err := fs.Parse(flagArgs); err != nil {
		os.Exit(2)
	}

	if len(args) > 1 {
		fmt.Fprintln(os.Stderr, "usage: go run ./dev/bootstrap [base_name] [-app app_name] [-module module_path] [-settings=false] [-dry-run]")
		os.Exit(2)
	}
	baseName := pick(firstArg(args), "")
	newApp := pick(*flagApp, baseName)
	newModule := pick(*flagModule, newApp, baseName)
	if newApp == "" || newModule == "" {
		fmt.Fprintln(os.Stderr, "usage: go run ./dev/bootstrap [base_name] [-app app_name] [-module module_path] [-settings=false] [-dry-run]")
		os.Exit(2)
	}
	includeSettings := *flagSettings

	cwd, _ := os.Getwd()
	gomodPath := filepath.Join(cwd, "go.mod")
	gomodBytes, err := os.ReadFile(gomodPath)
	check(err, "read go.mod")

	mf, err := modfile.Parse("go.mod", gomodBytes, nil)
	check(err, "parse go.mod")
	if mf.Module == nil || mf.Module.Mod.Path == "" {
		fatal(errors.New("module path missing in go.mod"), "get current module path")
	}
	oldModule := mf.Module.Mod.Path

	// Plan summary for user visibility
	var plan []string
	if newModule != "" && newModule != oldModule {
		plan = append(plan, fmt.Sprintf("Change module: %s -> %s", oldModule, newModule))
	} else {
		plan = append(plan, fmt.Sprintf("Module unchanged: %s", oldModule))
	}
	if newApp != "" {
		plan = append(plan, fmt.Sprintf("Set APPNAME to: %s", newApp))
	}
	plan = append(plan, fmt.Sprintf("Include persistent settings: %t", includeSettings))
	fmt.Println("Bootstrap plan:")
	for _, p := range plan {
		fmt.Println(" -", p)
	}
	if *flagDryRun {
		fmt.Println("Dry run requested; no files will be modified.")
		return
	}

	// 1) Update go.mod module path
	if newModule != "" && newModule != oldModule {
		if err := mf.AddModuleStmt(newModule); err != nil {
			fatal(err, "set new module path")
		}
		out, err := mf.Format()
		check(err, "format updated go.mod")
		err = os.WriteFile(gomodPath, out, 0o644)
		check(err, "write updated go.mod")
		fmt.Println("Updated go.mod module path")
	}

	// 2) Rewrite imports across .go files
	if newModule != "" && newModule != oldModule {
		countFiles, countImports, err := rewriteImports(cwd, oldModule, newModule)
		check(err, "rewrite imports")
		fmt.Printf("Rewrote imports in %d files (%d import specs)\n", countFiles, countImports)
	}

	effectiveModule := oldModule
	if newModule != "" {
		effectiveModule = newModule
	}

	// 3) Update APPNAME in cmd/app/consts/consts.go
	if newApp != "" {
		constsPath := filepath.Join(cwd, "cmd", "app", "consts", "consts.go")
		if _, err := os.Stat(constsPath); err == nil {
			updated, err := replaceAppName(constsPath, newApp)
			check(err, "update APPNAME in consts.go")
			if updated {
				fmt.Println("Updated APPNAME in cmd/app/consts/consts.go")
			} else {
				fmt.Println("APPNAME not changed (no const APPNAME found?)")
			}
		} else if errors.Is(err, os.ErrNotExist) {
			fmt.Println("Warning: consts.go not found; skipping APPNAME update")
		} else {
			check(err, "stat consts.go")
		}
	}

	// 4) Update .teamcity/settings.kts for app.name and ldflags module path and description
	teamCityPath := filepath.Join(cwd, ".teamcity", "settings.kts")
	if b, err := os.ReadFile(teamCityPath); err == nil {
		orig := string(b)
		repl := orig
		if newApp != "" {
			// param("app.name", "...")
			repl = regexp.MustCompile(`param\("app.name",\s*"[^"]*"\)`).ReplaceAllString(repl, fmt.Sprintf(`param("app.name", "%s")`, newApp))
			// description line like: description = "CI for <app>"
			repl = regexp.MustCompile(`description\s*=\s*"CI for [^"]*"`).ReplaceAllString(repl, fmt.Sprintf(`description = "CI for %s"`, pick(newApp, oldModule)))
		}
		if newModule != "" && newModule != oldModule {
			// Replace occurrences of old module path in ldflags lines
			repl = strings.ReplaceAll(repl, oldModule+"/cmd/app/consts.Version", newModule+"/cmd/app/consts.Version")
			repl = strings.ReplaceAll(repl, oldModule+"/cmd/app/consts.Commit", newModule+"/cmd/app/consts.Commit")
			repl = strings.ReplaceAll(repl, oldModule+"/cmd/app/consts.BuildDate", newModule+"/cmd/app/consts.BuildDate")
			repl = strings.ReplaceAll(repl, oldModule+"/cmd/app/consts", newModule+"/cmd/app/consts")
		}
		if repl != orig {
			err = os.WriteFile(teamCityPath, []byte(repl), 0o644)
			check(err, "write updated .teamcity/settings.kts")
			fmt.Println("Updated .teamcity/settings.kts")
		}
	}

	// 5) Optionally remove persistent settings support
	if !includeSettings {
		check(stripSettingsSupport(cwd, effectiveModule), "remove persistent settings support")
	}

	// 6) Update README.md with new app/module info
	updateReadme(cwd, oldModule, newModule, newApp, includeSettings)

	// 7) Update GoLand run configurations under dev/runConfigurations
	updateRunConfigurations(cwd, oldModule, newModule, newApp)

	// 8) Best-effort: run `go mod tidy` to settle dependencies after rewrite
	if err := runGoModTidy(cwd); err != nil {
		fmt.Println("Note: go mod tidy failed:", err)
	}

	// 9) Update .gormdb2struct.toml OutPackagePath to the correct module path
	gormConf := filepath.Join(cwd, ".gormdb2struct.toml")
	if b, err := os.ReadFile(gormConf); err == nil {
		orig := string(b)
		correct := fmt.Sprintf("OutPackagePath = \"%s/app/db\"", effectiveModule)
		re := regexp.MustCompile(`(?m)^OutPackagePath\s*=\s*"[^"]*"`)
		repl := re.ReplaceAllString(orig, correct)
		if repl != orig {
			if err := os.WriteFile(gormConf, []byte(repl), 0o644); err == nil {
				fmt.Println("Updated .gormdb2struct.toml OutPackagePath")
			}
		}
	}

	// 10) Update ci-local.sh and .golangci.yml if they exist
	updateCIConfig(cwd, oldModule, newModule)

	fmt.Println("Bootstrap completed successfully.")
}

func updateCIConfig(cwd, oldModule, newModule string) {
	if newModule == "" || newModule == oldModule {
		return
	}

	// Update .golangci.yml
	golangciPath := filepath.Join(cwd, ".golangci.yml")
	if b, err := os.ReadFile(golangciPath); err == nil {
		orig := string(b)
		// Replace old module path if it appears in path exclusions or rules
		repl := strings.ReplaceAll(orig, oldModule, newModule)
		if repl != orig {
			if err := os.WriteFile(golangciPath, []byte(repl), 0o644); err == nil {
				fmt.Println("Updated .golangci.yml")
			}
		}
	}

	// Update dev/ci-local.sh
	ciLocalPath := filepath.Join(cwd, "dev", "ci-local.sh")
	if b, err := os.ReadFile(ciLocalPath); err == nil {
		orig := string(b)
		repl := strings.ReplaceAll(orig, oldModule, newModule)
		if repl != orig {
			if err := os.WriteFile(ciLocalPath, []byte(repl), 0o644); err == nil {
				fmt.Println("Updated dev/ci-local.sh")
			}
		}
	}
}

func check(err error, context string) {
	if err != nil {
		fatal(err, context)
	}
}

func fatal(err error, context string) {
	fmt.Fprintf(os.Stderr, "bootstrap error (%s): %v\n", context, err)
	os.Exit(1)
}

func rewriteImports(root, oldModule, newModule string) (filesChanged int, importsChanged int, err error) {
	fset := token.NewFileSet()
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, werr error) error {
		if werr != nil {
			return werr
		}
		// Skip vendor and .git and dev/bootstrap itself
		if d.IsDir() {
			base := filepath.Base(path)
			if base == ".git" || base == "vendor" || base == ".idea" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		// Parse file
		file, perr := parser.ParseFile(fset, path, nil, parser.ParseComments)
		if perr != nil {
			return perr
		}
		changed := false
		for _, imp := range file.Imports {
			val := strings.Trim(imp.Path.Value, "\"")
			if strings.HasPrefix(val, oldModule) {
				newVal := newModule + strings.TrimPrefix(val, oldModule)
				if newVal != val {
					imp.Path.Value = fmt.Sprintf("\"%s\"", newVal)
					changed = true
					importsChanged++
				}
			}
		}
		if changed {
			var buf bytes.Buffer
			cfg := &printer.Config{Mode: printer.TabIndent | printer.UseSpaces, Tabwidth: 8}
			if err := cfg.Fprint(&buf, fset, file); err != nil {
				return err
			}
			if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
				return err
			}
			filesChanged++
		}
		return nil
	})
	return
}

func replaceAppName(constsPath, newApp string) (bool, error) {
	b, err := os.ReadFile(constsPath)
	if err != nil {
		return false, err
	}
	orig := string(b)
	re := regexp.MustCompile(`const\s+APPNAME\s*=\s*"[^"]*"`)
	repl := re.ReplaceAllString(orig, fmt.Sprintf("const APPNAME = \"%s\"", newApp))
	if repl == orig {
		return false, nil
	}
	return true, os.WriteFile(constsPath, []byte(repl), 0o644)
}

func runGoModTidy(dir string) error {
	cmd := exec.Command("go", "mod", "tidy")
	cmd.Dir = dir
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func pick(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

func partitionBootstrapArgs(args []string) ([]string, []string, error) {
	var flagArgs []string
	var positionalArgs []string

	flagsWithValues := map[string]bool{
		"-app":    true,
		"-module": true,
	}

	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			positionalArgs = append(positionalArgs, args[i+1:]...)
			break
		}
		if !strings.HasPrefix(arg, "-") || arg == "-" {
			positionalArgs = append(positionalArgs, arg)
			continue
		}

		flagArgs = append(flagArgs, arg)
		flagName := arg
		if idx := strings.Index(arg, "="); idx >= 0 {
			flagName = arg[:idx]
		}
		if !flagsWithValues[flagName] || strings.Contains(arg, "=") {
			continue
		}
		if i+1 >= len(args) {
			return nil, nil, fmt.Errorf("flag %s requires a value", flagName)
		}
		i++
		flagArgs = append(flagArgs, args[i])
	}

	return flagArgs, positionalArgs, nil
}

func firstArg(args []string) string {
	if len(args) == 0 {
		return ""
	}
	return args[0]
}

func updateReadme(cwd, oldModule, newModule, newApp string, includeSettings bool) {
	readmePath := filepath.Join(cwd, "README.md")
	if _, err := os.Stat(readmePath); err != nil {
		// README might not exist; best-effort
		return
	}

	// Determine effective module path and app name
	effectiveModule := oldModule
	if newModule != "" {
		effectiveModule = newModule
	}
	appName := newApp
	if appName == "" {
		// Fall back to module basename
		appName = filepath.Base(effectiveModule)
		if appName == "" {
			appName = "app"
		}
	}

	// Construct a brand new README.md that is specific to the app, with no template mentions
	ldflagsVersion := effectiveModule + "/cmd/app/consts.Version"

	var b strings.Builder
	b.WriteString("# ")
	b.WriteString(appName)
	if includeSettings {
		b.WriteString(" — Go CLI application with logging and settings integration\n\n")
	} else {
		b.WriteString(" — Go CLI application with logging integration\n\n")
	}

	b.WriteString("This repository contains the ")
	b.WriteString(appName)
	b.WriteString(" CLI tool. It provides:\n")
	b.WriteString("- A CLI using Kong\n")
	b.WriteString("- Application logging through github.com/dan-sherwin/go-applog\n")
	if includeSettings {
		b.WriteString("- Runtime logging/settings integration through github.com/dan-sherwin/go-app-runtime\n")
		b.WriteString("- Settings persistence via app_settings\n")
	}
	b.WriteString("- TeamCity CI setup\n\n")

	b.WriteString("## Quick start\n")
	b.WriteString("Build and run locally:\n\n")
	b.WriteString("```\n")
	b.WriteString("go build -o ./dist/")
	b.WriteString(appName)
	b.WriteString(" ./cmd\n")
	b.WriteString("./dist/")
	b.WriteString(appName)
	b.WriteString(" --help\n")
	b.WriteString("```\n\n")

	b.WriteString("Linux production build example:\n\n")
	b.WriteString("```\n")
	b.WriteString("GOOS=linux GOARCH=amd64 CGO_ENABLED=0 \\\n")
	b.WriteString("  go build -ldflags \"-X '")
	b.WriteString(ldflagsVersion)
	b.WriteString("=0.1.0'\" -o ./dist/")
	b.WriteString(appName)
	b.WriteString(" ./cmd\n")
	b.WriteString("```\n\n")

	b.WriteString("The binary exposes a CLI with commands registered under cmd/app/commands.")
	if includeSettings {
		b.WriteString(" See internal/foo for examples of adding a command and a setting.\n\n")
	} else {
		b.WriteString(" See internal/foo for an example command.\n\n")
	}

	b.WriteString("## Settings\n")
	if includeSettings {
		b.WriteString("- Persistent settings are stored under the user's config directory in an app-specific folder.\n")
	}
	b.WriteString("- The CLI does not change the working directory on startup, so relative paths continue to resolve from the shell's current directory.\n\n")

	b.WriteString("## Logging\n")
	b.WriteString("- Use `applog.Info`, `applog.Warn`, `applog.Error`, `applog.Debug`, and `applog.Debug2` through `applog.Debug5` in CLI code.\n")
	if includeSettings {
		b.WriteString("- `go-applog` owns logger setup; `go-app-runtime` owns the `log_level` setting when settings support is enabled.\n")
	} else {
		b.WriteString("- `go-applog` owns logger setup.\n")
	}
	b.WriteString("- Standard log keys include app, version, commit, buildDate, pid, user, and error.\n")
	if includeSettings {
		b.WriteString("- Set log level with `--logging.level` or the saved `log_level` setting\n\n")
	} else {
		b.WriteString("- Set log level with `--logging.level`\n\n")
	}

	b.WriteString("## Versioning\n")
	b.WriteString("- Version is injected via -ldflags into cmd/app/consts.Version\n\n")

	b.WriteString("## CI\n")
	b.WriteString("- .teamcity/settings.kts contains a build that runs go mod tidy, go vet, go test -race, and a Linux/amd64 build with ldflags\n")
	b.WriteString("- Optional Deploy configuration can use rsync/SSH; set parameters as needed (dest_user, dest_host, dest_path)\n\n")

	content := b.String()
	if err := os.WriteFile(readmePath, []byte(content), 0o644); err == nil {
		fmt.Println("Updated README.md")
	}
}

func stripSettingsSupport(cwd, modulePath string) error {
	cliHandlerPath := filepath.Join(cwd, "cmd", "app", "cli_handler.go")
	if err := os.WriteFile(cliHandlerPath, []byte(renderCLIHandlerWithoutSettings(modulePath)), 0o644); err != nil {
		return err
	}

	setupPath := filepath.Join(cwd, "cmd", "app", "setup.go")
	if err := os.WriteFile(setupPath, []byte(renderSetupWithoutSettings(modulePath)), 0o644); err != nil {
		return err
	}

	fooSettingsPath := filepath.Join(cwd, "internal", "foo", "settings.go")
	if err := os.Remove(fooSettingsPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}

	fmt.Println("Removed persistent settings integration")
	return nil
}

func renderCLIHandlerWithoutSettings(modulePath string) string {
	return fmt.Sprintf(`package app

import (
	"os"

	"%s/cmd/app/consts"

	"github.com/alecthomas/kong"
	"github.com/willabides/kongplete"
)

type (
	LoggingConfig struct {
		Level string %s
	}
	CLIConfig struct {
		Logging            LoggingConfig                   %s
		Commands
		InstallCompletions kongplete.InstallCompletions %s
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
`, modulePath, "`enum:\"error,warn,info,debug,debug2,debug3,debug4,debug5\" default:\"${logging_level}\" help:\"error, warn, info, debug, debug2, debug3, debug4, debug5\" group:\"logging\"`", "`embed:\"\" prefix:\"logging.\"`", "`cmd:\"\" name:\"completionscript\" help:\"Install shell completions (bash|zsh|fish).\" hidden:\"\"`")
}

func renderSetupWithoutSettings(modulePath string) string {
	return fmt.Sprintf(`package app

import (
	"os"

	"%s/cmd/app/consts"
	"%s/internal/foo"

	"github.com/dan-sherwin/go-applog"
	"github.com/dan-sherwin/go-utilities"
)

func init() {
	applog.Setup(applog.SetupOptions{
		AppName:   consts.APPNAME,
		Version:   consts.Version,
		Commit:    consts.Commit,
		BuildDate: consts.BuildDate,
		Output:    os.Stderr,
		Verbose:   true,
	})
	_ = applog.SetLevel(applog.LevelInfo)
}

func Setup() {
	vars["logging_level"] = applog.Level()
	vars[applog.SettingLogLevel] = applog.Level()
	utilities.MergeInto(vars, foo.CommandVars())
	processCLI()
	if err := applog.SetLevel(cliConfig.Logging.Level); err != nil {
		applog.Error("Failed to apply logging level", applog.String("level", cliConfig.Logging.Level), applog.String("error", err.Error()))
		os.Exit(1)
	}
}
`, modulePath, modulePath)
}

// updateRunConfigurations updates IntelliJ GoLand runConfigurations to reflect the new module/app names.
func updateRunConfigurations(cwd, oldModule, newModule, newApp string) {
	dir := filepath.Join(cwd, "dev", "runConfigurations")
	entries, err := os.ReadDir(dir)
	if err != nil {
		// Directory might not exist; nothing to do
		return
	}

	// Determine effective values
	effectiveModule := oldModule
	if newModule != "" {
		effectiveModule = newModule
	}
	ideaModuleName := filepath.Base(effectiveModule)
	appName := newApp
	if appName == "" {
		appName = ideaModuleName
		if appName == "" {
			appName = "app"
		}
	}

	reOldPkg := regexp.MustCompile(regexp.QuoteMeta(oldModule))

	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if !strings.HasSuffix(name, ".run.xml") {
			continue
		}
		path := filepath.Join(dir, name)
		b, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		orig := string(b)
		repl := orig

		// 1) Update <module name="..." />
		repl = regexp.MustCompile(`<module\s+name="[^"]*"\s*/>`).ReplaceAllString(repl, fmt.Sprintf(`<module name="%s" />`, ideaModuleName))

		// 2) Update package path if it matches old module path
		if newModule != "" && newModule != oldModule {
			// Only replace exact attribute values that contain the old module path
			repl = regexp.MustCompile(`<package\s+value="`+regexp.QuoteMeta(oldModule)+`[^"]*"\s*/>`).ReplaceAllStringFunc(repl, func(s string) string {
				return strings.ReplaceAll(s, oldModule, newModule)
			})
			// Also replace any free-text occurrences just in case
			repl = reOldPkg.ReplaceAllString(repl, newModule)
		}

		// 3) Update output binary name for main app run config: build/cli_app -> build/<appName>
		repl = strings.ReplaceAll(repl, "build/cli_app", "build/"+appName)

		if repl != orig {
			_ = os.WriteFile(path, []byte(repl), 0o644)
			fmt.Println("Updated run configuration:", filepath.Join("dev/runConfigurations", name))
		}
	}
}
