package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/NolanCotter/arrpilot/internal/app"
	"github.com/NolanCotter/arrpilot/internal/config"
	"github.com/NolanCotter/arrpilot/internal/discovery"
	"github.com/NolanCotter/arrpilot/internal/quality"
	"github.com/NolanCotter/arrpilot/internal/secrets"
	"github.com/NolanCotter/arrpilot/internal/tui"
	tea "github.com/charmbracelet/bubbletea"
)

const version = "0.2.0"

type options struct {
	configPath     string
	json           bool
	noColor        bool
	verbose        bool
	nonInteractive bool
	dryRun         bool
	fromDir        string
	purgeConfig    bool
	force          bool
	preset         string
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
	fs.StringVar(&o.fromDir, "from", "", "source directory for import")
	fs.BoolVar(&o.purgeConfig, "purge-config", false, "uninstall: also remove the managed config directory")
	fs.BoolVar(&o.force, "force", false, "restore/export: overwrite existing files")
	fs.StringVar(&o.preset, "preset", "", "quality preset name (quality command)")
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
	if command == "import" {
		root := o.fromDir
		if root == "" {
			root = fs.Arg(0)
		}
		if root == "" {
			return fmt.Errorf("import requires --from <existing-installation-root>")
		}
		imported, report, e := app.ImportExisting(root)
		if e != nil {
			return e
		}
		if e := config.Save(o.configPath, imported); e != nil {
			return e
		}
		return print(o, report)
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
		m, e := app.BackupWithDestination(c, fs.Arg(0))
		if e != nil {
			return e
		}
		return print(o, map[string]any{"files": len(m.Files), "bytes": m.TotalBytes, "services": m.Services})
	case "services":
		return print(o, c.Services)
	case "logs":
		out, e := app.Logs(ctx, c, fs.Arg(0))
		if e != nil {
			return e
		}
		fmt.Print(out)
		return nil
	case "repair":
		r, e := app.Repair(ctx, c)
		if e != nil {
			_ = print(o, r)
			return e
		}
		return print(o, r)
	case "restore":
		if e := app.Restore(c, fs.Arg(0), o.force, o.dryRun); e != nil {
			return e
		}
		if o.dryRun {
			fmt.Println("restore verified (dry-run; no files written)")
		} else {
			fmt.Println("restore complete")
		}
		return nil
	case "import-encrypted":
		source := fs.Arg(0)
		if source == "" {
			return fmt.Errorf("import-encrypted requires a source export file argument")
		}
		passphrase := secrets.Lookup("ARRPILOT_BACKUP_PASSPHRASE", "arrpilot-backup-passphrase")
		if passphrase == "" {
			return fmt.Errorf("ARRPILOT_BACKUP_PASSPHRASE is required for encrypted import")
		}
		if e := app.ImportEncrypted(c, source, passphrase, o.force, o.dryRun); e != nil {
			return e
		}
		if o.dryRun {
			fmt.Println("encrypted export verified (dry-run; no files written)")
		} else {
			fmt.Println("encrypted import complete")
		}
		return nil
	case "update":
		r, e := app.Update(ctx, c, o.dryRun)
		if e != nil {
			return e
		}
		return print(o, r)
	case "export":
		dest := fs.Arg(0)
		if dest == "" {
			return fmt.Errorf("export requires a destination file argument")
		}
		passphrase := secrets.Lookup("ARRPILOT_BACKUP_PASSPHRASE", "arrpilot-backup-passphrase")
		if passphrase == "" {
			return fmt.Errorf("ARRPILOT_BACKUP_PASSPHRASE is required for encrypted export")
		}
		if _, e := os.Stat(dest); e == nil && !o.force {
			return fmt.Errorf("export destination %s already exists (use --force to overwrite)", dest)
		}
		m, e := app.ExportEncrypted(c, dest, passphrase)
		if e != nil {
			return e
		}
		return print(o, map[string]any{"exported": dest, "files": len(m.Files), "bytes": m.TotalBytes})
	case "uninstall":
		return app.Uninstall(ctx, c, o.purgeConfig)
	case "quality":
		return qualityCommand(o, c, fs.Arg(0))
	case "recyclarr":
		return app.Recyclarr(ctx, c)
	case "configarr":
		return app.Configarr(ctx, c)
	case "support":
		dest := fs.Arg(0)
		if dest == "" {
			dest = filepath.Join(c.Paths.Backups, "support-"+time.Now().UTC().Format("20060102-150405")+".tar.gz")
		}
		info, e := app.SupportBundle(c, dest, version)
		if e != nil {
			return e
		}
		return print(o, map[string]any{"bundle": dest, "version": info.Version, "services": info.Services})
	default:
		return fmt.Errorf("unknown command %q", command)
	}
}

func qualityCommand(o options, c config.Config, arg string) error {
	preset := o.preset
	if preset == "" {
		preset = arg
	}
	if preset == "" {
		fmt.Printf("current preset: %s\n\n", c.Quality.Preset)
		for _, p := range quality.Presets() {
			fmt.Printf("  %-12s %s\n", p.Name, p.Description)
		}
		return nil
	}
	updated, e := quality.Apply(c, preset)
	if e != nil {
		return e
	}
	if e := config.Save(o.configPath, updated); e != nil {
		return e
	}
	fmt.Printf("quality preset set to %s\n", updated.Quality.Preset)
	return nil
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
	if !result.Saved() {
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
