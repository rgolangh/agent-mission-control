//go:build !darwin

// menubar_other.go: the menu-bar app is macOS-only, so elsewhere there is no
// component and nothing for uninstall to warn about.

package install

// menubarComponent reports nothing to install.
func menubarComponent(Env) (Component, bool, error) { return Component{}, false, nil }

// menubarUninstallNote has nothing to say.
func menubarUninstallNote(Env, Manifest) string { return "" }
