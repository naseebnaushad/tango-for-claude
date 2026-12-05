---
type: fix
area: prof
title: Sign-in reaches the new profile on Linux and Windows, and open profiles show as running
authors: [naseebnaushad]
branch: fix/linux-windows-signin-and-detection
cr: none
after_the_fact: false
---

## What changed and why
Reported on Linux (Arch, Hyprland, the `claude-desktop` community package) and on Windows:
signing in to a new desktop profile signed in the **default** profile instead, open
profiles never showed as running, and sync looked like it did nothing.

Three causes:
1. **The sign-in link went to the default profile.** Sign-in ends with a `claude://login/…`
   link. On macOS the system hands it to the app that is already open. On Linux and
   Windows it starts a new Claude process from the registered handler
   (`claude-desktop %U` / `"claude.exe" "%1"`), which has no `--user-data-dir`. Claude
   allows one process per data folder, so the link landed in a default-profile process
   (one was started if none was open) and that one took the sign-in.
2. **Linux never saw a Claude window running.** Electron rewrites
   `/proc/<pid>/cmdline` as one space-separated string, but Tango split it on NUL bytes,
   so no process matched. Every profile showed as not running, "open" started a second
   copy instead of focusing, sign-in didn't close other windows, and sync treated Claude
   as closed (it would update chat files under a running Claude).
3. **Data folders could fail to match (Windows).** The folder read back from a process
   was compared case-sensitively and could include the link that followed it, so a
   running profile could look closed.

## How it works (logic)
- New platform method `RouteSignInLinks(dataDir)` (`internal/ports/ports.go`).
  `SignInStart` calls it with the profile's folder before opening the window;
  `SignInDone` calls it with `""` to put the old handler back (also if launching fails).
  - **Linux** (`linux.go`): writes `~/.local/share/applications/tango-for-claude-signin.desktop`
    (`Exec=claude-desktop --user-data-dir=<dir> %U`) and makes it the default for
    `x-scheme-handler/claude` with `xdg-mime`. The previous default is kept in the entry
    (`X-Tango-Previous=`), so it comes back even after a crash. The `Exec` program is not
    quoted when it doesn't need to be: `xdg-mime` can't resolve a quoted program and
    silently ignores such a handler.
  - **Windows** (`windows.go`): sets `HKCU\Software\Classes\claude\shell\open\command` to
    `"claude.exe" "--user-data-dir=<dir>" "%1"`, keeping the old command in the
    `TangoPrevious` value. If there was no handler, Tango creates the key and removes it
    afterwards.
  - **macOS**: nothing to do.
  - Claude re-registers itself as the handler when the routed process starts, after the
    link has already been delivered; this is expected.
- Linux `RunningDesktop` reads both cmdline forms (`parseDesktopCmdline`).
- `dataDirFromCommand` (`common.go`) handles `"--user-data-dir=…"`,
  `--user-data-dir="…"` and unquoted values, and stops before a following option or link.
- `cleanPath` (`internal/app/profiles.go`) ignores case and quotes on Windows.

## Tests added and results
| ID | Case | Result |
|---|---|---|
| PROF-006 | Sign-in also routes links to the profile and restores them afterwards | ✅ |
| PROF-015 | Linux: routing writes the handler entry, keeps the real previous handler when routed twice, restores it and removes the entry (fake `xdg-mime`) | ✅ |
| PROF-016 | Linux: running windows found from Electron's rewritten cmdline and from NUL-separated ones; helper processes ignored | ✅ |
| PROF-017 | Data folder read from Linux, macOS and Windows command lines (quoted, unquoted, spaces, link after it) | ✅ |
| — | Real machine (Arch + Hyprland): `tango status` reports Claude running; `tango profile signin` closes the other window, `xdg-mime query` returns the Tango entry, the sign-in lands in the new profile (its log shows `authenticated` under its own account), the handler is restored afterwards | ✅ |
| — | Windows registry routing on a real PC | ⏭ needs a real Windows PC |

`go vet` is clean for Linux, macOS and Windows; Windows test binaries compile.

## Bugs fixed
- New desktop profile signs in to the default profile (Linux, Windows).
- Open profiles never show as running on Linux; sync treats Claude as closed.
- Running profiles could look closed on Windows because of case or quoting in the folder.

## Notes for users / upgrade steps
If a profile was signed in to the wrong seat before this fix, use **Sign in** on it again.
A chat that sync copies while a Claude window is open may only show in that window after
it is restarted.

## Technical notes
On Linux, Claude may warn `safeStorage not available, tokens will not persist` when it
can't detect a keyring (common on tiling window managers). Adding
`--password-store=gnome-libsecret` to `~/.config/claude-desktop-flags.conf` (read by the
`claude-desktop` launcher) makes it use gnome-keyring.

## Suggestions
None.
