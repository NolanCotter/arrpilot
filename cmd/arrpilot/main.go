package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"github.com/NolanCotter/arrpilot/internal/app"
	"github.com/NolanCotter/arrpilot/internal/config"
	"github.com/NolanCotter/arrpilot/internal/discovery"
	"github.com/NolanCotter/arrpilot/internal/tui"
	tea "github.com/charmbracelet/bubbletea"
	"os"
	"strings"
	"time"
)

const version = "0.1.0"

type options struct {
	configPath     string
	json           bool
	noColor        bool
	verbose        bool
	nonInteractive bool
	dryRun         bool
}

func main() {
	if e := run(os.Args[1:]); e != nil {
		fmt.Fprintln(os.Stderr, "arrpilot:", e)
		os.Exit(1)
	}
}
func run(args []string) error {
	command := "wizard"
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		command, args = args[0], args[1:]
	}
	fs := flag.NewFlagSet(command, flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	o := options{}
	fs.StringVar(&o.configPath, "config", "arrpilot.yaml", "configuration file")
	fs.BoolVar(&o.json, "json", false, "JSON output")
	fs.BoolVar(&o.noColor, "no-color", false, "disable terminal color")
	fs.BoolVar(&o.verbose, "verbose", false, "include diagnostic detail")
	fs.BoolVar(&o.nonInteractive, "non-interactive", false, "never prompt")
	fs.BoolVar(&o.dryRun, "dry-run", false, "show plan without changes")
	if e := fs.Parse(args); e != nil {
		return e
	}
	if command == "version" {
		fmt.Println(version)
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	if command == "init" {
		c := config.Default()
		return config.Save(o.configPath, c)
	}
	c, e := load(o.configPath)
	if e != nil {
		return e
	}
	switch command {
	case "wizard":
		return wizard(o, c)
	case "configure":
		return config.Save(o.configPath, c)
	case "plan":
		p, e := app.MakePlan(ctx, c)
		if e != nil {
			return e
		}
		return print(o, p)
	case "install":
		r, e := app.Install(ctx, c, o.dryRun)
		if e != nil {
			return e
		}
		return print(o, r)
	case "status", "doctor":
		return print(o, discovery.Scan(ctx, c))
	case "rollback":
		return app.Rollback(ctx, c)
	case "backup":
		return app.Backup(c, fs.Arg(0))
	case "services":
		return print(o, c.Services)
	case "logs", "repair", "restore", "update", "export", "uninstall", "import":
		return fmt.Errorf("%s is planned for a later phase; no changes were made", command)
	default:
		return fmt.Errorf("unknown command %q", command)
	}
}
func load(path string) (config.Config, error) {
	c, e := config.Load(path)
	if e != nil {
		if errors.Is(e, os.ErrNotExist) {
			return config.Config{}, fmt.Errorf("config %q does not exist; run `arrpilot init --config %s` first", path, path)
		}
		return config.Config{}, e
	}
	return c, c.Validate()
}
func wizard(o options, c config.Config) error {
	if o.nonInteractive {
		return fmt.Errorf("--non-interactive requires a command")
	}
	m, e := tea.NewProgram(tui.New(c)).Run()
	if e != nil {
		return e
	}
	result := m.(tui.Model)
	if !result.Completed() {
		return nil
	}
	return config.Save(o.configPath, result.Config)
}
func print(o options, value any) error {
	if o.json {
		b, e := json.MarshalIndent(value, "", "  ")
		if e != nil {
			return e
		}
		fmt.Println(string(b))
		return nil
	}
	fmt.Printf("%+v\n", value)
	return nil
}
