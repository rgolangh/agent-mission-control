//go:build linux

// systemd user service: what amc install writes and runs on Linux.

package install

import "path/filepath"

// Where distribution packages put things (packaging/ in the repository).
const (
	SystemBin  = "/usr/bin/amc"
	SystemUnit = "/usr/lib/systemd/user/agent-mission-control.service"
)

// servicePath is the systemd user unit install writes.
func (e Env) servicePath() string {
	return filepath.Join(e.Home, ".config", "systemd", "user", "agent-mission-control.service")
}

// serviceTool is the command that controls the service.
func serviceTool() string { return "systemctl" }

// serviceContents is the unit, pointing at the installed binary.
func (e Env) serviceContents() []byte {
	return []byte("# Written by amc install; reinstalling replaces it.\n" + UnitBody(e.BinPath()))
}

// UnitBody is the service without its header comment; the packaged unit
// (packaging/systemd) is UnitBody(SystemBin), which a test checks.
func UnitBody(bin string) string {
	return `[Unit]
Description=agent-mission-control: agent workflow state daemon
Documentation=https://github.com/rgolangh/agent-mission-control

[Service]
ExecStart=` + bin + ` serve -discover
Restart=on-failure
RestartSec=3

[Install]
WantedBy=default.target
`
}

// servicePost reloads the unit and (re)starts it.
func (e Env) servicePost() [][]string {
	return [][]string{
		{"systemctl", "--user", "daemon-reload"},
		{"systemctl", "--user", "enable", "agent-mission-control.service"},
		{"systemctl", "--user", "restart", "agent-mission-control.service"},
	}
}

// serviceStopCmd stops and disables the unit.
func serviceStopCmd() []string {
	return []string{"systemctl", "--user", "disable", "--now", "agent-mission-control.service"}
}

// serviceReloadCmd makes systemd re-read the unit file.
func serviceReloadCmd() []string { return []string{"systemctl", "--user", "daemon-reload"} }

// extraStopDirs are systemd's home-directory directories, which uninstall
// never removes.
func extraStopDirs() []string { return []string{".config/systemd", ".config/systemd/user"} }

// packagedWhy describes the package when install finds one.
func (e Env) packagedWhy() string { return "packaged: " + SystemBin + ", " + SystemUnit }

// Packaged reports whether the running binary is the one a distribution
// package installed, with the package's service next to it.
func (e Env) Packaged() bool {
	return e.Exe != "" && samePath(e.Exe, e.sys(SystemBin)) && exists(e.sys(SystemUnit))
}
