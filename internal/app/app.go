package app

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/NolanCotter/arrpilot/internal/backup"
	"github.com/NolanCotter/arrpilot/internal/config"
	"github.com/NolanCotter/arrpilot/internal/deploy"
	"github.com/NolanCotter/arrpilot/internal/discovery"
	"github.com/NolanCotter/arrpilot/internal/importer"
	"github.com/NolanCotter/arrpilot/internal/integrations"
	"github.com/NolanCotter/arrpilot/internal/secrets"
	"github.com/NolanCotter/arrpilot/internal/transaction"
	"github.com/NolanCotter/arrpilot/internal/validation"
)

type Plan struct {
	Scan     discovery.Report `json:"scan"`
	Compose  string           `json:"compose"`
	Warnings []string         `json:"warnings"`
}

func MakePlan(ctx context.Context, c config.Config) (Plan, error) {
	if e := c.Validate(); e != nil {
		return Plan{}, e
	}
	compose, e := deploy.RedactedPreview(c)
	if e != nil {
		return Plan{}, e
	}
	p := Plan{Scan: discovery.Scan(ctx, c), Compose: compose}
	if c.Network.Exposure == "lan" {
		p.Warnings = append(p.Warnings, "Administrative interfaces bind to all LAN addresses; do not expose them through router port forwarding.")
	}
	if c.Services.Gluetun.Enabled && (c.Services.QBittorrent.Enabled || c.Services.SABnzbd.Enabled) {
		p.Warnings = append(p.Warnings, "Gluetun is enabled: qBittorrent/SABnzbd publish their ports through the gluetun service and share its network namespace.")
	}
	for _, port := range p.Scan.Ports {
		if !port.Available {
			p.Warnings = append(p.Warnings, fmt.Sprintf("port %d is unavailable: %s", port.Port, port.Detail))
		}
	}
	return p, nil
}

func Install(ctx context.Context, c config.Config, dryRun bool) (validation.Report, error) {
	return InstallWithRunner(ctx, c, dryRun, deploy.CommandRunner{})
}

func InstallWithRunner(ctx context.Context, c config.Config, dryRun bool, runner deploy.Runner) (validation.Report, error) {
	p, e := MakePlan(ctx, c)
	if e != nil {
		return validation.Report{}, e
	}
	if dryRun {
		return validation.Report{Checks: []validation.Check{{Name: "dry-run", Status: "warn", Detail: "plan only; no changes were made"}}}, nil
	}
	for _, port := range p.Scan.Ports {
		if !port.Available {
			return validation.Report{}, fmt.Errorf("port %d is unavailable: %s", port.Port, port.Detail)
		}
	}
	files, e := deploy.WriteAssets(c)
	if e != nil {
		return validation.Report{}, fmt.Errorf("write generated assets: %w", e)
	}
	j := transaction.New(deploy.ProjectDirectory(c), deploy.ComposePath(c), files)
	if e = transaction.Save(c.Installation.Root, j); e != nil {
		return validation.Report{}, e
	}
	report, e := execute(ctx, c, runner)
	if e != nil {
		return fail(c, j, e), e
	}
	if report.Failed() {
		e := fmt.Errorf("verification failed")
		return fail(c, j, e), e
	}
	j.Status = "complete"
	if e = transaction.Save(c.Installation.Root, j); e != nil {
		return report, e
	}
	return report, nil
}

// Repair regenerates assets, redeploys and re-applies every integration —
// the full self-healing path. User data and service config are preserved.
func Repair(ctx context.Context, c config.Config) (validation.Report, error) {
	return RepairWithRunner(ctx, c, deploy.CommandRunner{})
}

func RepairWithRunner(ctx context.Context, c config.Config, runner deploy.Runner) (validation.Report, error) {
	if e := c.Validate(); e != nil {
		return validation.Report{}, e
	}
	var report validation.Report
	if e := deploy.PrepareDirectories(c); e != nil {
		report.Checks = append(report.Checks, validation.Check{Name: "repair: directories", Status: "fail", Detail: e.Error()})
		return report, e
	}
	report.Checks = append(report.Checks, validation.Check{Name: "repair: directories", Status: "pass", Detail: "config and data directories ensured"})
	files, e := deploy.WriteAssets(c)
	if e != nil {
		report.Checks = append(report.Checks, validation.Check{Name: "repair: assets", Status: "fail", Detail: e.Error()})
		return report, fmt.Errorf("regenerate assets: %w", e)
	}
	report.Checks = append(report.Checks, validation.Check{Name: "repair: assets", Status: "pass", Detail: "Compose assets regenerated"})
	j := transaction.New(deploy.ProjectDirectory(c), deploy.ComposePath(c), files)
	j.Status = "repair"
	if e = transaction.Save(c.Installation.Root, j); e != nil {
		return report, e
	}
	execReport, e := execute(ctx, c, runner)
	report.Checks = append(report.Checks, execReport.Checks...)
	if e != nil {
		j.Status = "failed"
		j.Failure = e.Error()
		_ = transaction.Save(c.Installation.Root, j)
		return report, e
	}
	if report.Failed() {
		j.Status = "failed"
		j.Failure = "verification failed"
		_ = transaction.Save(c.Installation.Root, j)
		return report, fmt.Errorf("repair verification failed")
	}
	j.Status = "complete"
	if e = transaction.Save(c.Installation.Root, j); e != nil {
		return report, e
	}
	return report, nil
}

// execute validates and applies the Compose project, then runs integration
// configuration and end-to-end verification.
func execute(ctx context.Context, c config.Config, runner deploy.Runner) (validation.Report, error) {
	if e := deploy.Validate(ctx, c, runner); e != nil {
		return validation.Report{}, e
	}
	// Pre-seed the qBittorrent WebUI password hash before first start
	// so the operator-supplied password (env/keyring) is the one the
	// fresh container expects; never overwrites an existing hash.
	if c.Services.QBittorrent.Enabled {
		pw := secrets.Lookup("ARRPILOT_QBIT_PASSWORD", "arrpilot-qbittorrent-password")
		if e := deploy.EnsureQBittorrentPasswordConfig(c.Installation.Root, pw); e != nil {
			return validation.Report{}, fmt.Errorf("seed qBittorrent WebUI password: %w", e)
		}
	}
	if e := deploy.Apply(ctx, c, runner); e != nil {
		return validation.Report{}, e
	}
	keys, e := collectKeys(ctx, c)
	if e != nil {
		return validation.Report{}, e
	}
	warnings, e := configureAll(ctx, c, keys)
	if e != nil {
		return validation.Report{}, e
	}
	report := validation.Verify(ctx, c, keys)
	for _, w := range warnings {
		report.Warn("integration", w)
	}
	return report, nil
}

func fail(c config.Config, j transaction.Journal, cause error) validation.Report {
	j.Status = "failed"
	j.Failure = cause.Error()
	_ = transaction.Save(c.Installation.Root, j)
	return validation.Report{Checks: []validation.Check{{Name: "install", Status: "fail", Detail: cause.Error()}}}
}

func Rollback(ctx context.Context, c config.Config) error {
	return RollbackWithRunner(ctx, c, deploy.CommandRunner{})
}

func RollbackWithRunner(ctx context.Context, c config.Config, runner deploy.Runner) error {
	j, e := transaction.Load(c.Installation.Root)
	if e != nil {
		return fmt.Errorf("load transaction: %w", e)
	}
	if e = deploy.Down(ctx, c, runner); e != nil {
		return e
	}
	j.Status = "rolled_back"
	return transaction.Save(c.Installation.Root, j)
}

// Update pulls fresh images and redeploys. With dryRun it only reports the
// images that would be pulled.
func Update(ctx context.Context, c config.Config, dryRun bool) (validation.Report, error) {
	return UpdateWithRunner(ctx, c, dryRun, deploy.CommandRunner{})
}

func UpdateWithRunner(ctx context.Context, c config.Config, dryRun bool, runner deploy.Runner) (validation.Report, error) {
	var report validation.Report
	record := func(status, verb string) {
		for _, named := range c.EnabledServices() {
			img := named.Service.Image
			if img == "" {
				img = "lscr.io/linuxserver/" + named.ID + ":latest"
			}
			report.Checks = append(report.Checks, validation.Check{Name: "update: " + named.ID, Status: status, Detail: verb + " " + img})
		}
	}
	if dryRun {
		record("pass", "would pull")
		return report, nil
	}
	if e := deploy.Pull(ctx, c, runner); e != nil {
		record("fail", "pull failed for")
		return report, e
	}
	if e := deploy.Apply(ctx, c, runner); e != nil {
		record("fail", "redeploy failed for")
		return report, e
	}
	record("pass", "pulled")
	return report, nil
}

func Logs(ctx context.Context, c config.Config, service string) (string, error) {
	return LogsWithRunner(ctx, c, service, deploy.CommandRunner{})
}

func LogsWithRunner(ctx context.Context, c config.Config, service string, runner deploy.Runner) (string, error) {
	return deploy.Logs(ctx, c, runner, service)
}

// Uninstall stops the Compose project and removes ArrPilot-generated files
// listed in the transaction journal. User data is never removed. With
// purgeConfig the managed config directory is removed as well.
func Uninstall(ctx context.Context, c config.Config, purgeConfig bool) error {
	return UninstallWithRunner(ctx, c, purgeConfig, deploy.CommandRunner{})
}

func UninstallWithRunner(ctx context.Context, c config.Config, purgeConfig bool, runner deploy.Runner) error {
	j, jerr := transaction.Load(c.Installation.Root)
	if e := deploy.Down(ctx, c, runner); e != nil {
		return e
	}
	if jerr == nil {
		for _, f := range j.GeneratedFiles {
			rel, e := filepath.Rel(deploy.ProjectDirectory(c), f)
			if e != nil || strings.HasPrefix(rel, "..") {
				continue
			}
			_ = os.Remove(f)
		}
		j.Status = "uninstalled"
		_ = transaction.Save(c.Installation.Root, j)
	}
	if purgeConfig {
		if e := os.RemoveAll(filepath.Join(c.Installation.Root, "config")); e != nil {
			return fmt.Errorf("purge config: %w", e)
		}
	}
	return nil
}

func BackupWithDestination(c config.Config, destination string) (backup.Manifest, error) {
	if destination == "" {
		destination = filepath.Join(c.Paths.Backups, "arrpilot-backup-"+time.Now().UTC().Format("20060102-150405"))
	}
	return backup.Create(c, destination)
}

func Backup(c config.Config, destination string) error {
	_, e := BackupWithDestination(c, destination)
	return e
}

func Restore(c config.Config, source string, force, dryRun bool) error {
	if source == "" {
		return fmt.Errorf("restore requires a backup directory argument")
	}
	return backup.Restore(source, c.Installation.Root, backup.RestoreOptions{Force: force, DryRun: dryRun})
}

func ExportEncrypted(c config.Config, destination, passphrase string) (backup.Manifest, error) {
	return backup.ExportEncrypted(c, destination, passphrase)
}

func ImportEncrypted(c config.Config, source, passphrase string, force, dryRun bool) error {
	return backup.ImportEncrypted(source, passphrase, c.Installation.Root, backup.RestoreOptions{Force: force, DryRun: dryRun})
}

func SupportBundle(c config.Config, destination, version string) (backup.SupportInfo, error) {
	scan := discovery.Scan(context.Background(), c)
	scanBytes, _ := json.Marshal(scan)
	return backup.CreateSupportBundle(c, destination, version, scanBytes)
}

func ImportExisting(root string) (config.Config, importer.Report, error) {
	return importer.Import(root)
}

func Recyclarr(ctx context.Context, c config.Config) error {
	return RecyclarrWithRunner(ctx, c, deploy.CommandRunner{})
}

func RecyclarrWithRunner(ctx context.Context, c config.Config, runner deploy.Runner) error {
	if !c.Quality.Recyclarr.Enabled {
		return fmt.Errorf("recyclarr is not enabled (set quality.recyclarr.enabled: true and rerun install)")
	}
	return deploy.RunRecyclarr(ctx, c, runner)
}

// Configarr runs the one-off Configarr sync against the generated
// config/compose project.
func Configarr(ctx context.Context, c config.Config) error {
	return ConfigarrWithRunner(ctx, c, deploy.CommandRunner{})
}

func ConfigarrWithRunner(ctx context.Context, c config.Config, runner deploy.Runner) error {
	if !c.Services.Configarr.Enabled {
		return fmt.Errorf("configarr is not enabled (set services.configarr.enabled: true and rerun install)")
	}
	return deploy.RunConfigarr(ctx, c, runner)
}

// collectKeys gathers *arr API keys from service config files plus optional
// tokens supplied through the environment (never persisted in YAML).
func collectKeys(ctx context.Context, c config.Config) (map[string]string, error) {
	keys := map[string]string{}
	arrServices := []string{"sonarr", "radarr", "prowlarr", "lidarr"}
	var pending []string
	for _, id := range arrServices {
		named, _ := c.ServiceByID(id)
		if named.Service.Enabled {
			pending = append(pending, id)
		}
	}
	for len(pending) > 0 {
		var next []string
		for _, id := range pending {
			key, e := integrations.DiscoverArrAPIKey(c, id)
			if e != nil {
				next = append(next, id)
				continue
			}
			keys[id] = key
		}
		pending = next
		if len(pending) == 0 {
			break
		}
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("timed out waiting for API keys (%v): %w", pending, ctx.Err())
		case <-time.After(2 * time.Second):
		}
	}
	envTokens := map[string]string{
		"jellyfin": "ARRPILOT_JELLYFIN_API_KEY",
		"emby":     "ARRPILOT_EMBY_API_KEY",
		"plex":     "ARRPILOT_PLEX_TOKEN",
		"bazarr":   "ARRPILOT_BAZARR_API_KEY",
		"sabnzbd":  "ARRPILOT_SABNZBD_API_KEY",
		"seerr":    "ARRPILOT_SEERR_API_KEY",
	}
	for id, env := range envTokens {
		if named, _ := c.ServiceByID(id); named.Service.Enabled {
			// Env first, then the OS keyring (secret-tool) under
			// arrpilot-<id>-api-key (arrpilot-plex-token for Plex).
			keyringName := "arrpilot-" + id + "-api-key"
			if id == "plex" {
				keyringName = "arrpilot-plex-token"
			}
			if v := secrets.Lookup(env, keyringName); v != "" {
				keys[id] = v
			}
		}
	}
	if named, _ := c.ServiceByID("sabnzbd"); named.Service.Enabled && keys["sabnzbd"] == "" {
		if k, e := integrations.DiscoverSABnzbdAPIKey(c); e == nil {
			keys["sabnzbd"] = k
		}
	}
	// qBittorrent's WebUI password travels in the keys map under its
	// service ID so validation can log in the same way configure does.
	if named, _ := c.ServiceByID("qbittorrent"); named.Service.Enabled {
		if v := secrets.Lookup("ARRPILOT_QBIT_PASSWORD", "arrpilot-qbittorrent-password"); v != "" {
			keys["qbittorrent"] = v
		}
	}
	return keys, nil
}

func endpoint(port int) string { return fmt.Sprintf("http://127.0.0.1:%d", port) }
func internalEndpoint(service string, port int) string {
	return fmt.Sprintf("http://%s:%d", service, port)
}
func internalPortFor(c config.Config, id string) int {
	named, _ := c.ServiceByID(id)
	return deploy.InternalPort(id, named.Service)
}

func configureAll(ctx context.Context, c config.Config, keys map[string]string) ([]string, error) {
	var warnings []string
	if e := configureCore(ctx, c, keys); e != nil {
		return warnings, e
	}
	warnings = append(warnings, configureOptional(ctx, c, keys)...)
	return warnings, nil
}

// configureCore wires qBittorrent (and SABnzbd categories) into the *arr
// apps and Prowlarr indexers sync. Failures here abort the install.
func configureCore(ctx context.Context, c config.Config, keys map[string]string) error {
	password := keys["qbittorrent"]
	if password == "" {
		password = secrets.Lookup("ARRPILOT_QBIT_PASSWORD", "arrpilot-qbittorrent-password")
	}
	if c.Services.QBittorrent.Enabled && strings.TrimSpace(password) == "" {
		return fmt.Errorf("ARRPILOT_QBIT_PASSWORD (or keyring arrpilot-qbittorrent-password) is required to configure qBittorrent safely")
	}
	if c.Services.QBittorrent.Enabled {
		user := secrets.Lookup("ARRPILOT_QBIT_USERNAME", "arrpilot-qbittorrent-username")
		if user == "" {
			user = "admin"
		}
		// qBittorrent rejects Host headers whose port differs from
		// its listening port, so present the internal endpoint's
		// host:port even when dialing through the mapped host port.
		hostHeader := fmt.Sprintf("127.0.0.1:%d", deploy.InternalPort("qbittorrent", c.Services.QBittorrent))
		qbit, err := integrations.LoginQBittorrent(ctx, endpoint(c.Services.QBittorrent.Port), user, password, hostHeader)
		if err != nil {
			return err
		}
		categories := map[string]string{}
		if c.Services.Sonarr.Enabled {
			categories["sonarr"] = "/data/torrents/complete/tv"
		}
		if c.Services.Radarr.Enabled {
			categories["radarr"] = "/data/torrents/complete/movies"
		}
		if c.Services.Lidarr.Enabled {
			categories["music"] = "/data/torrents/complete/music"
		}
		if err = qbit.Configure(ctx, categories, "/data/torrents/incomplete"); err != nil {
			return err
		}
		qbitInternal := integrations.Instance{BaseURL: internalEndpoint("qbittorrent", deploy.InternalPort("qbittorrent", c.Services.QBittorrent))}
		arrs := []struct {
			enabled  bool
			name     string
			id       string
			version  string
			port     int
			category string
			root     string
		}{
			{c.Services.Sonarr.Enabled, "Sonarr", "sonarr", "v3", c.Services.Sonarr.Port, "sonarr", "/data/media/tv"},
			{c.Services.Radarr.Enabled, "Radarr", "radarr", "v3", c.Services.Radarr.Port, "radarr", "/data/media/movies"},
			{c.Services.Lidarr.Enabled, "Lidarr", "lidarr", "v1", c.Services.Lidarr.Port, "music", "/data/media/music"},
		}
		for _, a := range arrs {
			if !a.enabled {
				continue
			}
			s := integrations.ArrService{Name: a.name, Client: integrations.NewClient(), APIVersion: a.version}
			instance := integrations.Instance{BaseURL: endpoint(a.port), APIKey: keys[a.id]}
			if err = s.ConfigureDownloadClient(ctx, instance, qbitInternal, user, password, a.category); err != nil {
				return err
			}
			if err = s.AddRootFolder(ctx, instance, a.root); err != nil {
				return err
			}
		}
	}
	if c.Services.Prowlarr.Enabled {
		p := integrations.Prowlarr{Client: integrations.NewClient()}
		i := integrations.Instance{BaseURL: endpoint(c.Services.Prowlarr.Port), APIKey: keys["prowlarr"]}
		apps := []struct {
			enabled bool
			name    string
			id      string
		}{
			{c.Services.Sonarr.Enabled, "Sonarr", "sonarr"},
			{c.Services.Radarr.Enabled, "Radarr", "radarr"},
			{c.Services.Lidarr.Enabled, "Lidarr", "lidarr"},
		}
		for _, a := range apps {
			if !a.enabled {
				continue
			}
			if err := p.AddApplication(ctx, i, a.name, a.name, internalEndpoint(a.id, internalPortFor(c, a.id)), keys[a.id]); err != nil {
				return err
			}
		}
	}
	return nil
}

// configureOptional wires Phase 2+ connections. Problems are warnings, not
// failures: the core stack is already deployed and verified.
func configureOptional(ctx context.Context, c config.Config, keys map[string]string) []string {
	var warnings []string
	warn := func(format string, args ...any) {
		warnings = append(warnings, fmt.Sprintf(format, args...))
	}
	client := integrations.NewClient()

	// SABnzbd download clients in every enabled *arr.
	if c.Services.SABnzbd.Enabled {
		sabKey := keys["sabnzbd"]
		if sabKey == "" {
			warn("SABnzbd enabled but no API key found (set ARRPILOT_SABNZBD_API_KEY); download-client wiring skipped")
		} else {
			sab := integrations.Instance{BaseURL: internalEndpoint("sabnzbd", deploy.InternalPort("sabnzbd", c.Services.SABnzbd)), APIKey: sabKey}
			arrs := []struct {
				enabled  bool
				name     string
				id       string
				version  string
				port     int
				category string
			}{
				{c.Services.Sonarr.Enabled, "Sonarr", "sonarr", "v3", c.Services.Sonarr.Port, "sonarr"},
				{c.Services.Radarr.Enabled, "Radarr", "radarr", "v3", c.Services.Radarr.Port, "radarr"},
				{c.Services.Lidarr.Enabled, "Lidarr", "lidarr", "v1", c.Services.Lidarr.Port, "music"},
			}
			for _, a := range arrs {
				if !a.enabled {
					continue
				}
				s := integrations.ArrService{Name: a.name, Client: client, APIVersion: a.version}
				instance := integrations.Instance{BaseURL: endpoint(a.port), APIKey: keys[a.id]}
				if err := s.ConfigureSABnzbdClient(ctx, instance, sab, a.category); err != nil {
					warn("%s SABnzbd client: %v", a.name, err)
				}
			}
		}
	}

	// Bazarr <-> *arr settings.
	if c.Services.Bazarr.Enabled {
		b := integrations.Bazarr{Client: client}
		inst := integrations.Instance{BaseURL: endpoint(c.Services.Bazarr.Port), APIKey: keys["bazarr"]}
		for _, a := range []struct {
			enabled bool
			id      string
			port    int
		}{
			{c.Services.Sonarr.Enabled, "sonarr", c.Services.Sonarr.Port},
			{c.Services.Radarr.Enabled, "radarr", c.Services.Radarr.Port},
		} {
			if !a.enabled {
				continue
			}
			base := internalEndpoint(a.id, internalPortFor(c, a.id))
			if err := b.ConfigureArr(ctx, inst, a.id, base, keys[a.id]); err != nil {
				warn("Bazarr %s settings: %v", a.id, err)
			}
		}
	}

	// Seerr server registration.
	if c.Services.Seerr.Enabled {
		s := integrations.Seerr{Client: client}
		inst := integrations.Instance{BaseURL: endpoint(c.Services.Seerr.Port), APIKey: keys["seerr"]}
		if c.Services.Sonarr.Enabled {
			srv := integrations.ArrServer{Hostname: "sonarr", Port: internalPortFor(c, "sonarr"), APIKey: keys["sonarr"]}
			if err := s.AddSonarr(ctx, inst, srv); err != nil {
				warn("Seerr Sonarr registration: %v", err)
			}
		}
		if c.Services.Radarr.Enabled {
			srv := integrations.ArrServer{Hostname: "radarr", Port: internalPortFor(c, "radarr"), APIKey: keys["radarr"]}
			if err := s.AddRadarr(ctx, inst, srv); err != nil {
				warn("Seerr Radarr registration: %v", err)
			}
		}
	}

	// Media-server libraries.
	if c.Services.Jellyfin.Enabled {
		j := integrations.Jellyfin{Client: client}
		inst := integrations.Instance{BaseURL: endpoint(c.Services.Jellyfin.Port), APIKey: keys["jellyfin"]}
		if keys["jellyfin"] == "" {
			warn("Jellyfin enabled but ARRPILOT_JELLYFIN_API_KEY is unset; library wiring skipped")
		} else {
			if err := j.AddLibraryFolder(ctx, inst, "TV Shows", "tvshows", []string{"/data/media/tv"}); err != nil {
				warn("Jellyfin TV library: %v", err)
			}
			if err := j.AddLibraryFolder(ctx, inst, "Movies", "movies", []string{"/data/media/movies"}); err != nil {
				warn("Jellyfin Movies library: %v", err)
			}
		}
	}
	if c.Services.Emby.Enabled {
		e := integrations.Emby{Client: client}
		inst := integrations.Instance{BaseURL: endpoint(c.Services.Emby.Port), APIKey: keys["emby"]}
		if keys["emby"] == "" {
			warn("Emby enabled but ARRPILOT_EMBY_API_KEY is unset; library wiring skipped")
		} else {
			if err := e.AddLibraryFolder(ctx, inst, "TV Shows", "tvshows", []string{"/data/media/tv"}); err != nil {
				warn("Emby TV library: %v", err)
			}
			if err := e.AddLibraryFolder(ctx, inst, "Movies", "movies", []string{"/data/media/movies"}); err != nil {
				warn("Emby Movies library: %v", err)
			}
		}
	}
	if c.Services.Plex.Enabled {
		p := integrations.Plex{Client: client}
		inst := integrations.Instance{BaseURL: endpoint(c.Services.Plex.Port), APIKey: keys["plex"]}
		if keys["plex"] == "" {
			warn("Plex enabled but ARRPILOT_PLEX_TOKEN is unset; library wiring skipped")
		} else {
			if err := p.CreateLibrarySection(ctx, inst, "Movies", "movie", "/data/media/movies"); err != nil {
				warn("Plex Movies section: %v", err)
			}
			if err := p.CreateLibrarySection(ctx, inst, "TV Shows", "show", "/data/media/tv"); err != nil {
				warn("Plex TV section: %v", err)
			}
		}
	}
	return warnings
}
