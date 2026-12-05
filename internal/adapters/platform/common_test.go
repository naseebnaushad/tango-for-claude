package platform

import "testing"

// PROF-017: the data folder is read back from every command-line shape the
// three systems produce, so a running profile is recognised as running.
func TestDataDirFromCommand(t *testing.T) {
	cases := map[string]string{
		// Linux (Electron rewrites the command line, space-separated).
		"/usr/lib/claude-desktop/claude-desktop --ozone-platform=wayland --user-data-dir=/home/u/.claude-profile/profiles/p1": "/home/u/.claude-profile/profiles/p1",
		// macOS ps output, path with spaces, more options after it.
		"/Applications/Claude.app/Contents/MacOS/Claude --user-data-dir=/Users/a b/.claude-profile/profiles/p1 --foo": "/Users/a b/.claude-profile/profiles/p1",
		// Sign-in handler launch: the link follows the folder.
		"/usr/bin/claude-desktop --user-data-dir=/x/p1 claude://login/google-auth?code=1": "/x/p1",
		// Windows, launched by Tango (Go quotes arguments with spaces).
		`C:\Users\a\AppData\Local\AnthropicClaude\app-1.0.0\claude.exe "--user-data-dir=C:\Users\a b\.claude-profile\profiles\p1"`: `C:\Users\a b\.claude-profile\profiles\p1`,
		// Windows, launched by the routed claude:// handler.
		`"C:\x\claude.exe" "--user-data-dir=C:\Users\a\.claude-profile\profiles\p1" "claude://login/google-auth?code=1"`: `C:\Users\a\.claude-profile\profiles\p1`,
		// Windows, no spaces, so no quotes.
		`C:\x\claude.exe --user-data-dir=C:\Users\a\.claude-profile\profiles\p1`: `C:\Users\a\.claude-profile\profiles\p1`,
		// Value quoted after the equals sign.
		`claude.exe --user-data-dir="C:\a b\p1" --x`: `C:\a b\p1`,
		// Default profile.
		`C:\x\claude.exe`: "",
	}
	for in, want := range cases {
		if got := dataDirFromCommand(in); got != want {
			t.Errorf("%s\n got %q\nwant %q", in, got, want)
		}
	}
}

func TestRegValue(t *testing.T) {
	out := "\r\nHKEY_CURRENT_USER\\Software\\Classes\\claude\\shell\\open\\command\r\n" +
		"    (Default)    REG_SZ    \"C:\\x\\claude.exe\" \"%1\"\r\n" +
		"    TangoPrevious    REG_SZ    \r\n"
	if v, ok := regValue(out, ""); !ok || v != `"C:\x\claude.exe" "%1"` {
		t.Fatalf("default: %q %v", v, ok)
	}
	if v, ok := regValue(out, "TangoPrevious"); !ok || v != "" {
		t.Fatalf("empty value: %q %v", v, ok)
	}
	if _, ok := regValue("ERROR: The system was unable to find the specified registry key or value.", "TangoPrevious"); ok {
		t.Fatal("missing value reported as present")
	}
}
