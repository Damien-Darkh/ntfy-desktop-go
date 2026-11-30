// Command ntfy-desktop is a lightweight ntfy desktop client.
package main

import (
	"flag"
	"log"
	"path/filepath"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/driver/desktop"

	"github.com/Damien-Darkh/ntfy-desktop-go/assets"
	"github.com/Damien-Darkh/ntfy-desktop-go/internal/config"
	"github.com/Damien-Darkh/ntfy-desktop-go/internal/core"
	"github.com/Damien-Darkh/ntfy-desktop-go/internal/health"
	"github.com/Damien-Darkh/ntfy-desktop-go/internal/instance"
	"github.com/Damien-Darkh/ntfy-desktop-go/internal/ntfy"
	"github.com/Damien-Darkh/ntfy-desktop-go/internal/store"
	"github.com/Damien-Darkh/ntfy-desktop-go/internal/ui"
)

const appID = "io.github.damien-darkh.ntfydesktop"

func main() {
	hidden := flag.Bool("hidden", false, "start minimized to the tray (for autostart at login)")
	flag.Parse()

	// Only one copy may run: a second launch asks the first one to show its
	// window and exits. This must happen before the database is opened.
	lock, alreadyRunning := instance.Acquire()
	if alreadyRunning {
		return
	}
	if lock != nil {
		defer lock.Close()
	}

	// --- settings and database ----------------------------------------------
	cfg, err := config.Load()
	if err != nil {
		log.Printf("config: %v", err) // defaults are used; the app still starts
	}

	dir, err := config.Dir()
	if err != nil {
		log.Fatalf("config directory: %v", err)
	}
	st, err := store.Open(filepath.Join(dir, "messages.db"))
	if err != nil {
		log.Fatalf("open database: %v", err)
	}
	defer st.Close()

	// --- window ----------------------------------------------------------------
	a := app.NewWithID(appID)
	a.Settings().SetTheme(ui.NewDesktopTheme())
	a.SetIcon(fyne.NewStaticResource("icon.png", assets.AppIcon))

	w := a.NewWindow("ntfy Desktop")
	w.Resize(fyne.NewSize(860, 560))
	// Hide instead of quit, so the listener keeps running in the tray.
	w.SetCloseIntercept(w.Hide)

	history := ui.NewHistoryView(w, st)
	history.SetCompact(cfg.CompactList)
	w.SetContent(history.Content())

	// --- background pipeline: ntfy -> manager -> channel -> controller -> UI ----
	incoming := make(chan store.Message, 64)
	mgr := ntfy.NewManager(st, incoming)
	ctrl := core.New(st, incoming)

	// cfg, tray and the history view are only touched on the UI goroutine:
	// callbacks from Fyne run there, and other goroutines use fyne.Do.
	var (
		tray         *ui.Tray
		mainMenu     *fyne.MainMenu
		dndMenuItem  *fyne.MenuItem
		dndTimer     *time.Timer
		syncDND      func()
		openSettings func()
	)

	// refreshUnread syncs the tray badge with the database.
	refreshUnread := func() {
		n, err := st.UnreadCount()
		if err != nil {
			log.Printf("unread count: %v", err)
			return
		}
		tray.SetUnread(n)
	}
	history.OnChanged = refreshUnread

	saveCfg := func() {
		if err := config.Save(cfg); err != nil {
			log.Printf("save config: %v", err)
		}
	}

	// --- notifications: bursts are shown as one summary ------------------------
	notifier := core.NewCoalescer(
		func(n core.Notification) { a.SendNotification(fyne.NewNotification(n.Title, n.Body)) },
		func(d time.Duration, f func()) { time.AfterFunc(d, func() { fyne.Do(f) }) },
	)

	// --- connection status -------------------------------------------------------
	mon := health.NewMonitor(func(s health.Status) {
		fyne.Do(func() {
			history.SetConnection(s)
			if s.Healthy() {
				tray.SetProblem("")
			} else {
				tray.SetProblem(s.Text)
			}
		})
	})
	defer mon.Stop()

	// --- Do Not Disturb, with optional end time ---------------------------------
	dndDetail := func() string {
		if cfg.DNDUntil == 0 {
			return ""
		}
		return "until " + time.Unix(cfg.DNDUntil, 0).Format("15:04")
	}

	// scheduleDNDExpiry switches a timed pause off by itself when it ends.
	scheduleDNDExpiry := func() {
		if dndTimer != nil {
			dndTimer.Stop()
			dndTimer = nil
		}
		if !cfg.DND || cfg.DNDUntil == 0 {
			return
		}
		wait := time.Until(time.Unix(cfg.DNDUntil, 0)) + time.Second
		if wait < time.Second {
			wait = time.Second
		}
		dndTimer = time.AfterFunc(wait, func() {
			fyne.Do(func() {
				if cfg.DND && cfg.DNDUntil != 0 && !cfg.DNDActive(time.Now()) {
					cfg.DND, cfg.DNDUntil = false, 0
					saveCfg()
					syncDND()
				}
			})
		})
	}

	// syncDND shows the Do Not Disturb state in the tray, the window and the File menu.
	syncDND = func() {
		active := cfg.DNDActive(time.Now())
		detail := ""
		if active {
			detail = dndDetail()
		}
		tray.SetDND(active, detail)
		history.SetDND(active, detail)

		label := "Do Not Disturb"
		if active {
			w.SetTitle("ntfy Desktop – Do Not Disturb")
			label = "✓ Do Not Disturb"
			if detail != "" {
				label += " (" + detail + ")"
			}
		} else {
			w.SetTitle("ntfy Desktop")
		}
		dndMenuItem.Label = label
		mainMenu.Refresh()
	}

	setDND := func(on bool, until time.Time) {
		cfg.DND = on
		cfg.DNDUntil = 0
		if on && !until.IsZero() {
			cfg.DNDUntil = until.Unix()
		}
		saveCfg()
		scheduleDNDExpiry()
		syncDND()
	}
	toggleDND := func() { setDND(!cfg.DNDActive(time.Now()), time.Time{}) }

	history.OnToggleDND = toggleDND
	history.OnCompactChange = func(compact bool) {
		cfg.CompactList = compact
		saveCfg()
	}

	// --- hot reload ----------------------------------------------------------------
	// applyConfig runs at startup and after every Save in the settings window.
	applyConfig := func(c config.Config) {
		cfg = c
		if n, err := st.Prune(c.RetentionDays); err != nil {
			log.Printf("prune: %v", err)
		} else if n > 0 {
			log.Printf("pruned %d old messages", n)
		}
		history.SetSubscriptions(c.Subscriptions)
		if err := mgr.Apply(c.Subscriptions); err != nil {
			log.Printf("subscribe: %v", err)
			dialog.ShowError(err, w)
		}
		mon.SetSubscriptions(c.Subscriptions)
		tray.SetStyle(c.TrayStyle)
		scheduleDNDExpiry()
		syncDND()
		refreshUnread()
	}

	// saveConfig is called by the settings window when the user presses Save.
	saveConfig := func(c config.Config) error {
		// These are changed outside the settings window; keep their live values.
		c.DND, c.DNDUntil, c.CompactList = cfg.DND, cfg.DNDUntil, cfg.CompactList
		if err := config.Save(c); err != nil {
			return err
		}
		applyConfig(c)
		return nil
	}
	openSettings = func() { ui.ShowSettings(a, cfg, saveConfig) }

	tray = ui.SetupTray(a, w, ui.TrayHandlers{
		OnSettings:    func() { openSettings() },
		OnMarkAllRead: history.MarkEverythingRead,
		OnToggleDND:   toggleDND,
	}, cfg.TrayStyle)

	// --- File menu and keyboard shortcuts ---------------------------------------------
	scSettings := &desktop.CustomShortcut{KeyName: fyne.KeyComma, Modifier: fyne.KeyModifierControl}
	scMarkAll := &desktop.CustomShortcut{KeyName: fyne.KeyA, Modifier: fyne.KeyModifierControl | fyne.KeyModifierShift}
	scFind := &desktop.CustomShortcut{KeyName: fyne.KeyF, Modifier: fyne.KeyModifierControl}

	settingsItem := fyne.NewMenuItem("Settings…", func() { openSettings() })
	settingsItem.Shortcut = scSettings
	markAllItem := fyne.NewMenuItem("Mark all as read", history.MarkEverythingRead)
	markAllItem.Shortcut = scMarkAll
	dndMenuItem = fyne.NewMenuItem("Do Not Disturb", toggleDND)
	pauseHour := fyne.NewMenuItem("Pause notifications for 1 hour", func() {
		setDND(true, time.Now().Add(time.Hour))
	})
	pauseMorning := fyne.NewMenuItem("Pause until tomorrow (07:00)", func() {
		setDND(true, core.NextTime(time.Now(), 7, 0))
	})
	mainMenu = fyne.NewMainMenu(fyne.NewMenu("File",
		settingsItem,
		markAllItem,
		fyne.NewMenuItemSeparator(),
		dndMenuItem,
		pauseHour,
		pauseMorning,
		fyne.NewMenuItemSeparator(),
		fyne.NewMenuItem("Quit", a.Quit),
	))
	w.SetMainMenu(mainMenu)

	w.Canvas().AddShortcut(scSettings, func(fyne.Shortcut) { openSettings() })
	w.Canvas().AddShortcut(scMarkAll, func(fyne.Shortcut) { history.MarkEverythingRead() })
	w.Canvas().AddShortcut(scFind, func(fyne.Shortcut) { history.FocusSearch() })
	w.Canvas().SetOnTypedKey(func(ev *fyne.KeyEvent) {
		if ev.Name == fyne.KeyEscape {
			history.ClearSearch()
		}
	})

	// --- new messages ---------------------------------------------------------------------
	// Called from the controller goroutine, so all UI work goes through fyne.Do.
	ctrl.OnNewMessage = func(m store.Message) {
		fyne.Do(func() {
			history.Reload()
			refreshUnread()

			// Do Not Disturb and quiet hours keep the message in the history but
			// skip the notification; the coalescer turns bursts into one summary.
			if core.ShouldNotify(m, cfg, time.Now()) {
				notifier.Add(m, time.Now())
			}
		})
	}

	go mgr.Run()
	go ctrl.Run()

	a.Lifecycle().SetOnStarted(func() {
		if lock != nil {
			// A second launch lands here and brings this window to the front.
			go lock.Serve(func() {
				fyne.Do(func() {
					w.Show()
					w.RequestFocus()
				})
			})
		}
		go mon.Run()
		applyConfig(cfg)
		if len(cfg.Subscriptions) == 0 {
			openSettings() // first run: ask for a topic right away
		}
	})

	// The window is shown at start so the app is usable even when no tray is
	// visible (e.g. GNOME without the AppIndicator extension). With -hidden it
	// starts in the tray; launching the app again then shows the window.
	if !*hidden {
		w.Show()
	}
	a.Run()
}
