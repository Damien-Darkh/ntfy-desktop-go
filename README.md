# ntfy Desktop (Go + Fyne)

A lightweight ntfy client for Linux and Windows: system tray icon with an unread
badge, native desktop notifications, searchable message history, several
servers and topics, Do Not Disturb with timers, and quiet hours.

## Build and run

    go mod tidy
    go build ./cmd/ntfy-desktop
    ./ntfy-desktop            # or: make run

Prerequisites per OS (Fyne needs a C compiler and graphics headers) are in the
development plan, section 6. Run the unit tests with `go test ./...`.

## Features

- **Topics:** several servers and topics, Bearer token or Basic auth, import of the
  ntfy CLI config. Changes in Settings apply immediately, no restart.
- **History:** searchable list with day headers (Today, Yesterday, Earlier), unread
  tracking, priority colours plus URGENT / HIGH labels, an `⚡ Action` label for
  messages with buttons, emoji tags. Switch between 3-line and 2-line rows.
- **Message dialog:** full text, priority, link and action buttons, **Copy text** and
  **Delete**.
- **Connection status:** the bottom of the sidebar shows `Connected · 3 topics`,
  `Reconnecting (host)…` or `Auth error on <topic> (401)`, and the tray icon gets a
  warning badge. This comes from a small probe next to the live stream (every 30 s,
  every 10 s while unreachable): it tells you the server answers and accepts your
  credentials, not that the stream itself is open.
- **Do Not Disturb:** button in the window, tray menu and File menu (shows a check
  mark). The File menu also has *Pause notifications for 1 hour* and *Pause until
  tomorrow (07:00)*; a timed pause ends by itself. Messages are still stored.
- **Quiet hours:** a daily time window in Settings (may cross midnight).
- **Urgent bypass:** priority 5 messages always notify, even in Do Not Disturb and
  quiet hours.
- **Notification bursts:** the first 3 messages in a 2-second window notify one by
  one; the rest are shown as one summary ("12 new messages across 3 topics").
  Urgent messages are never held back.
- **Action buttons:** ntfy `view` actions open the URL; `http` actions send the
  request after a confirmation that shows the method and URL. Other kinds
  (such as Android `broadcast`) are ignored.
- **Tray icon:** four states (idle, unread dot, Do Not Disturb moon, problem warning)
  in three styles (colored, light glyph, dark glyph; pick one in Settings).
- **Single instance:** starting the app again brings the running window to the front.
- **Start at login:** one checkbox in Settings, on Linux and Windows.

## Keyboard shortcuts

| Keys | Action |
|---|---|
| Ctrl+, | Open Settings |
| Ctrl+F | Focus the search field |
| Ctrl+Shift+A | Mark all as read |
| Esc | Clear the search field |

## Linux: tray icon on GNOME

Fyne's tray uses the StatusNotifier / AppIndicator protocol. KDE Plasma
supports it natively. **GNOME hides tray icons unless the "AppIndicator and
KStatusNotifierItem Support" extension is installed and enabled.** On
Ubuntu/Debian the package is usually `gnome-shell-extension-appindicator`
(confirm the name on your release); log out and back in afterwards.
Without a tray the app still works: the window opens at start, and Do Not
Disturb is in the File menu and in the window. On GNOME's top bar the light or
dark glyph styles (Settings → Startup & History → Tray icon) are easier to see
than the colored bell.

## Packaging

Install the Fyne CLI once: `go install fyne.io/tools/cmd/fyne@latest`

- **Linux:** `make package-linux` creates a `.tar.xz` in `cmd/ntfy-desktop/`
  (desktop entry and install script included). An AppImage is not produced.
- **Windows:** run `make package-windows` on Windows (MSYS2 MinGW-w64 shell). The
  result is an `.exe` with the icon embedded. If a console window shows up when
  you start it, build with
  `go build -ldflags="-H windowsgui -s -w" -o ntfy-desktop.exe ./cmd/ntfy-desktop`.
- **Windows from Linux:** `fyne-cross` (needs Docker):
  `go install github.com/fyne-io/fyne-cross@latest`, then
  `fyne-cross windows -arch=amd64 ./cmd/ntfy-desktop`.

`cmd/ntfy-desktop/FyneApp.toml` and `Icon.png` exist only for `fyne package`.
Change the version in both `FyneApp.toml` files together.

## Start at login

Settings → Startup & History → "Start ntfy Desktop at login". The app then starts
minimized to the tray (`-hidden`); starting it again shows the window.

- **Linux:** writes `~/.config/autostart/ntfy-desktop.desktop` (works on GNOME,
  KDE and other desktops that follow the XDG autostart standard).
- **Windows:** writes the value `NtfyDesktop` under
  `HKCU\Software\Microsoft\Windows\CurrentVersion\Run` (current user only, no
  administrator rights needed).

The entry points at the binary you are running. If you move or rebuild the app
somewhere else, open Settings and tick the box again. A `go run` build is
rejected, because its temporary binary disappears. Switch it off by unticking the
box; the entry is removed.

**On GNOME without the AppIndicator extension there is no tray icon, so a
minimized start shows nothing.** Install the extension (see above), or start
the app again to bring the window up.

## Where things are stored

In `os.UserConfigDir()/ntfy-desktop/`:

- `config.json`: topics, servers, tokens, quiet hours, Do Not Disturb, tray style,
  retention. **Tokens and passwords are stored unencrypted** (file mode 0600).
  Revisit if you need more protection.
- `messages.db`: SQLite message history, pruned at startup and after saving
  settings (default: 30 days).

## Behaviour notes

- First run of a topic receives only new messages. After a restart or a
  dropped connection the client asks the server for everything since the last
  stored message; duplicates are dropped by message ID.
- Native notifications carry only a title and text (a Fyne limitation). Links and
  action buttons live in the history window.
- The single-instance check uses the loopback port 127.0.0.1:47329. If another
  program holds that port, the app still starts, without the check.
- The connection probe sends one small request per topic every 30 seconds. ntfy.sh
  rate limits requests per visitor; a handful of topics stays far below it.

## Design

The UI follows the design prototype (`ntfy_desktop_0_1_0_ui_ux_design_prototype_sample_suite.html`)
and the handoff in `docs/ui-handoff.md`. Colors and the Fyne theme live in
`internal/ui/theme.go`; icons are in `assets/` (see `assets/assets.go`).
