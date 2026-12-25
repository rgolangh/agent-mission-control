//go:build !linux && !darwin

// Everywhere else there is no service manager install knows: it copies the
// binary and the integrations and leaves running the daemon to the user.

package install

func (e Env) servicePath() string { return "" }

func (e Env) serviceContents() []byte { return nil }

func (e Env) servicePost() [][]string { return nil }

func serviceStopCmd() []string { return nil }

func serviceReloadCmd() []string { return nil }

func serviceTool() string { return "" }

func extraStopDirs() []string { return nil }

func (e Env) packagedWhy() string { return "" }

func (e Env) Packaged() bool { return false }
