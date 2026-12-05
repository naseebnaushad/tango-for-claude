// Package platform implements ports.Platform for macOS, Windows and Linux.
// Each OS has its own file, chosen by Go build constraints.
package platform

import (
	"context"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

// Timeout bounds every helper command the app runs.
const Timeout = 15 * time.Second

// output runs a command with a timeout and returns its standard output.
func output(name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), Timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	hide(cmd)
	b, err := cmd.Output()
	return string(b), err
}

// start launches a program detached from this app and doesn't wait for it.
func start(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	detach(cmd) // not hidden: these are windows the user wants to see
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

// unquotedEnd ends an unquoted --user-data-dir value: the next option or a
// link (claude://...) that the handler passed after it. Paths may hold spaces.
var unquotedEnd = regexp.MustCompile(`\s+(--|"|[A-Za-z][A-Za-z0-9+.-]*://)`)

// dataDirFromCommand extracts --user-data-dir from a process command line.
// The value may be quoted ("--user-data-dir=C:\a b" or --user-data-dir="a b",
// as Windows writes it) or not (as macOS and Linux show it).
func dataDirFromCommand(cmdline string) string {
	const flag = "--user-data-dir="
	i := strings.Index(cmdline, flag)
	if i < 0 {
		return ""
	}
	rest := cmdline[i+len(flag):]
	switch {
	case i > 0 && cmdline[i-1] == '"': // "--user-data-dir=..."
		rest, _, _ = strings.Cut(rest, `"`)
	case strings.HasPrefix(rest, `"`): // --user-data-dir="..."
		rest, _, _ = strings.Cut(rest[1:], `"`)
	default:
		if loc := unquotedEnd.FindStringIndex(rest); loc != nil {
			rest = rest[:loc[0]]
		}
	}
	return strings.TrimSpace(rest)
}

// regValue reads one string value from `reg query` output, whose lines look
// like "    <name>    REG_SZ    <data>". The default value's name is
// "(Default)" in English Windows, so callers pass "" to take the first value.
// ok is false when the value isn't listed.
func regValue(out, name string) (string, bool) {
	for _, line := range strings.Split(strings.ReplaceAll(out, "\r", ""), "\n") {
		line = strings.TrimSpace(line)
		for _, typ := range []string{"    REG_SZ", "    REG_EXPAND_SZ"} {
			n, data, found := strings.Cut(line, typ)
			if !found || (name != "" && !strings.EqualFold(strings.TrimSpace(n), name)) {
				continue
			}
			return strings.TrimSpace(data), true
		}
	}
	return "", false
}

// posixQuote quotes a value for a POSIX shell.
func posixQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// posixCLICommand is the shell command for a CLI profile on macOS and Linux.
func posixCLICommand(configDir string) string {
	if configDir == "" {
		return "claude"
	}
	return "CLAUDE_CONFIG_DIR=" + posixQuote(configDir) + " claude"
}

func exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// symlinkDir and symlinkFile are the POSIX link implementations.
func symlinkDir(target, link string) error { return os.Symlink(target, link) }

func symlinkFile(target, link string) (bool, error) {
	if err := os.Symlink(target, link); err != nil {
		return false, err
	}
	return true, nil
}
