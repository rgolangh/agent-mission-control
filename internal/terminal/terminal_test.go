package terminal

import "testing"

func env(vars map[string]string) func(string) string {
	return func(k string) string { return vars[k] }
}

func TestDetectKitty(t *testing.T) {
	got := Detect(env(map[string]string{"KITTY_WINDOW_ID": "7", "KITTY_LISTEN_ON": "unix:/run/user/1000/kitty-3858"}))
	if got == nil || *got != (Terminal{Kind: "kitty", Address: "unix:/run/user/1000/kitty-3858", Target: "7"}) {
		t.Fatalf("Detect = %+v", got)
	}
	if got := Detect(env(map[string]string{"KITTY_WINDOW_ID": "7"})); got != nil {
		t.Errorf("no remote control socket: Detect = %+v, want nil", got)
	}
	if got := Detect(env(nil)); got != nil {
		t.Errorf("not in a terminal: Detect = %+v, want nil", got)
	}
}

func TestDetectIterm(t *testing.T) {
	got := Detect(env(map[string]string{"TERM_PROGRAM": "iTerm.app", "ITERM_SESSION_ID": "w0t2p1:809486BF-B11F-4EB3-BBEB-C52A65D62262"}))
	if got == nil || *got != (Terminal{Kind: "iterm2", Target: "w0t2p1:809486BF-B11F-4EB3-BBEB-C52A65D62262"}) {
		t.Fatalf("Detect = %+v, want iterm2 with the session id", got)
	}
	if got := Detect(env(map[string]string{"TERM_PROGRAM": "iTerm.app"})); got != nil {
		t.Errorf("no session id: Detect = %+v, want nil", got)
	}
	if got := Detect(env(map[string]string{"TERM_PROGRAM": "Apple_Terminal", "ITERM_SESSION_ID": "w0t2p1:ABC"})); got != nil {
		t.Errorf("not iTerm: Detect = %+v, want nil", got)
	}
	if got := Detect(env(map[string]string{"TERM_PROGRAM": "iTerm.app", "KITTY_WINDOW_ID": "7", "KITTY_LISTEN_ON": "unix:/tmp/kitty"})); got == nil || got.Kind != "kitty" {
		t.Errorf("kitty wins over iterm2: Detect = %+v", got)
	}
}

func TestValid(t *testing.T) {
	for _, tc := range []struct {
		t    Terminal
		want bool
	}{
		{Terminal{"kitty", "unix:/run/user/1000/kitty-1", "7"}, true},
		{Terminal{"kitty", "unix:@mykitty", "12"}, true},
		{Terminal{"kitty", "tcp:localhost:1234", "7"}, false}, // sockets only: a port is anyone's
		{Terminal{"kitty", "unix:relative/path", "7"}, false},
		{Terminal{"kitty", "unix:/tmp/k\n", "7"}, false},
		{Terminal{"kitty", "--help", "7"}, false},
		{Terminal{"kitty", "unix:/tmp/k", "0"}, false},
		{Terminal{"kitty", "unix:/tmp/k", "07"}, false},
		{Terminal{"kitty", "unix:/tmp/k", "7 or 8"}, false},
		{Terminal{"kitty", "unix:/tmp/k", "-1"}, false},
		{Terminal{"xterm", "unix:/tmp/k", "7"}, false},
		{Terminal{"iterm2", "", "w0t2p1:809486BF"}, true},
		{Terminal{"iterm2", "", "w0t2p1:\n"}, false},
		{Terminal{"iterm2", "", ""}, false},
		{Terminal{"iterm2", "", "w0t2p1:\x07"}, false},
	} {
		if got := tc.t.Valid(); got != tc.want {
			t.Errorf("%+v.Valid() = %v, want %v", tc.t, got, tc.want)
		}
	}
	var none *Terminal
	if none.Valid() {
		t.Error("nil is valid")
	}
}
