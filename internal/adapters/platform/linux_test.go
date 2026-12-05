//go:build linux

package platform

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// PROF-011: start at login set by 0.1.0-beta.1 ("Tandem for Claude") moves to
// Tango's autostart entry and points at the new program.
func TestLinuxMigratesOldAutostart(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", "")
	l := Linux{HomeDir: t.TempDir()}
	if l.MigrateOldAutostart("/opt/tango") {
		t.Fatal("migrated with nothing to migrate")
	}
	old := filepath.Join(l.configHome(), "autostart", "tandem-for-claude.desktop")
	if err := os.MkdirAll(filepath.Dir(old), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(old, []byte("[Desktop Entry]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !l.MigrateOldAutostart("/opt/tango") {
		t.Fatal("old entry not migrated")
	}
	if exists(old) {
		t.Fatal("old entry left behind")
	}
	b, err := os.ReadFile(l.autostartPath())
	if err != nil || !strings.Contains(string(b), `"/opt/tango" --background`) || !strings.Contains(string(b), "Name=Tango for Claude") {
		t.Fatal("new entry missing or wrong")
	}
}

// PROF-016: Electron rewrites /proc/<pid>/cmdline without NUL separators;
// running windows must still be found, with their data folder.
func TestLinuxParsesDesktopCmdline(t *testing.T) {
	cases := []struct {
		raw    string
		ok     bool
		folder string
	}{
		{"/usr/lib/claude-desktop/claude-desktop --ozone-platform=wayland --user-data-dir=/home/u/.claude-profile/profiles/p1", true, "/home/u/.claude-profile/profiles/p1"},
		{"/usr/lib/claude-desktop/claude-desktop --ozone-platform=wayland claude://login/google-auth?code=x", true, ""},
		{"/usr/lib/claude-desktop/claude-desktop --type=renderer --user-data-dir=/x", false, ""},
		{"/usr/bin/claude-desktop\x00--user-data-dir=/a b\x00", true, "/a b"},
		{"/usr/bin/claude-desktop\x00--type=gpu-process\x00", false, ""},
		{"/usr/bin/bash\x00-c\x00claude-desktop\x00", false, ""},
	}
	for _, c := range cases {
		app, ok := parseDesktopCmdline(1, []byte(c.raw))
		if ok != c.ok || app.DataDir != c.folder {
			t.Errorf("%q: got ok=%v folder=%q", c.raw, ok, app.DataDir)
		}
	}
}

// PROF-015: during a Linux sign-in, claude:// links open Claude on the
// profile's data folder, and the previous handler comes back afterwards.
func TestLinuxRoutesSignInLinks(t *testing.T) {
	home, bin := t.TempDir(), t.TempDir()
	t.Setenv("XDG_DATA_HOME", "")
	log := filepath.Join(home, "xdg-mime.log")
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write("claude-desktop", "")
	write("xdg-mime", `echo "$@" >> `+log+`
[ "$1" = query ] && echo previous.desktop
exit 0
`)
	t.Setenv("PATH", bin+":/usr/bin:/bin")
	l := Linux{HomeDir: home}

	if err := l.RouteSignInLinks("/data/profiles/p1"); err != nil {
		t.Fatal(err)
	}
	// Routing twice (e.g. a second sign-in) must keep the real previous handler.
	if err := l.RouteSignInLinks("/data/profiles/p1"); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(l.signInEntryPath())
	if err != nil {
		t.Fatal(err)
	}
	entry := string(b)
	// Unquoted: xdg-mime can't resolve a quoted program and skips the handler.
	if !strings.Contains(entry, "Exec="+filepath.Join(bin, "claude-desktop")+" --user-data-dir=/data/profiles/p1 %U\n") ||
		!strings.Contains(entry, "MimeType=x-scheme-handler/claude;") ||
		!strings.Contains(entry, "X-Tango-Previous=previous.desktop\n") {
		t.Fatal(entry)
	}
	if err := l.RouteSignInLinks(""); err != nil {
		t.Fatal(err)
	}
	if exists(l.signInEntryPath()) {
		t.Fatal("sign-in entry left behind")
	}
	calls, _ := os.ReadFile(log)
	want := "query default x-scheme-handler/claude\n" +
		"default tango-for-claude-signin.desktop x-scheme-handler/claude\n" +
		"default tango-for-claude-signin.desktop x-scheme-handler/claude\n" +
		"default previous.desktop x-scheme-handler/claude\n"
	if string(calls) != want {
		t.Fatalf("xdg-mime calls:\n%s", calls)
	}
}
