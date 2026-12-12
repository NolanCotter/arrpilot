package discovery

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"runtime"
	"strings"

	"github.com/NolanCotter/arrpilot/internal/config"
)

type Report struct {
	OS            string       `json:"os"`
	Architecture  string       `json:"architecture"`
	Docker        Check        `json:"docker"`
	DockerCompose Check        `json:"dockerCompose"`
	Ports         []PortStatus `json:"ports"`
	PathChecks    []Check      `json:"pathChecks"`
}
type Check struct {
	Name   string `json:"name"`
	Ready  bool   `json:"ready"`
	Detail string `json:"detail"`
}
type PortStatus struct {
	Port      int    `json:"port"`
	Available bool   `json:"available"`
	Detail    string `json:"detail"`
}

func Scan(ctx context.Context, c config.Config) Report {
	r := Report{OS: runtime.GOOS, Architecture: runtime.GOARCH}
	r.Docker = commandCheck(ctx, "Docker Engine", "docker", "version", "--format", "{{.Server.Version}}")
	r.DockerCompose = commandCheck(ctx, "Docker Compose", "docker", "compose", "version", "--short")
	for _, port := range enabledPorts(c) {
		r.Ports = append(r.Ports, checkPort(port))
	}
	for _, p := range []struct{ n, p string }{{"installation root", c.Installation.Root}, {"data", c.Paths.Data}, {"downloads", c.Paths.Downloads}, {"movies", c.Paths.Movies}, {"television", c.Paths.Television}, {"music", c.Paths.Music}, {"backups", c.Paths.Backups}} {
		r.PathChecks = append(r.PathChecks, pathCheck(p.n, p.p))
	}
	return r
}

func commandCheck(ctx context.Context, name, program string, args ...string) Check {
	out, err := exec.CommandContext(ctx, program, args...).CombinedOutput()
	if err != nil {
		return Check{Name: name, Detail: strings.TrimSpace(string(out)) + ": " + err.Error()}
	}
	return Check{Name: name, Ready: true, Detail: strings.TrimSpace(string(out))}
}
func checkPort(port int) PortStatus {
	l, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return PortStatus{Port: port, Detail: err.Error()}
	}
	_ = l.Close()
	return PortStatus{Port: port, Available: true, Detail: "available"}
}
func pathCheck(name, p string) Check {
	info, err := os.Stat(p)
	if err != nil {
		if os.IsNotExist(err) {
			return Check{Name: name, Detail: "missing (will be created during install)"}
		}
		return Check{Name: name, Detail: err.Error()}
	}
	if !info.IsDir() {
		return Check{Name: name, Detail: "exists but is not a directory"}
	}
	f, err := os.CreateTemp(p, ".arrpilot-write-test-")
	if err != nil {
		return Check{Name: name, Detail: err.Error()}
	}
	_ = f.Close()
	_ = os.Remove(f.Name())
	return Check{Name: name, Ready: true, Detail: "writable"}
}
func enabledPorts(c config.Config) []int {
	var p []int
	for _, s := range c.EnabledServices() {
		// Gluetun publishes the download-client ports itself; its own
		// proxy port is still probed.
		p = append(p, s.Service.Port)
	}
	return p
}
