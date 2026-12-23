//go:build !darwin

package install

import "testing"

// The menu-bar app does not exist outside macOS, so a plan there must not
// offer it (and `amc install -only menubar` must be an unknown component).
func TestPlanHasNoMenubarOutsideDarwin(t *testing.T) {
	e, _, _ := testEnv(t)
	comps, err := Plan(e)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range comps {
		if c.Name == "menubar" {
			t.Fatalf("menubar is macOS-only; plan has %+v", c)
		}
	}
}
