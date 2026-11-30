package ui

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/Damien-Darkh/ntfy-desktop-go/internal/autostart"
	"github.com/Damien-Darkh/ntfy-desktop-go/internal/config"
)

const (
	authNone   = "No authentication"
	authBearer = "Bearer token"
	authBasic  = "Basic auth"
)

// trayStyleChoices maps the labels in the Settings window to the stored values.
var trayStyleChoices = []struct{ style, label string }{
	{config.TrayColor, "Color (teal bell)"},
	{config.TrayLight, "Light glyph (for dark panels)"},
	{config.TrayDark, "Dark glyph (for light panels)"},
}

// settingsWindow is remembered so a second "Settings" click focuses the open
// window instead of opening another one.
var settingsWindow fyne.Window

// ShowSettings opens the settings window. It edits a copy of current; nothing
// changes until the user presses Save, which calls onSave. onSave writes the
// config and hot-reloads the app; if it returns an error the window stays open.
//
// The window has three tabs: Topics, Notifications, and Startup & History.
func ShowSettings(a fyne.App, current config.Config, onSave func(config.Config) error) {
	if settingsWindow != nil {
		settingsWindow.RequestFocus()
		return
	}
	win := a.NewWindow("ntfy Desktop – Settings")
	settingsWindow = win
	win.SetOnClosed(func() { settingsWindow = nil })

	draft := current
	draft.Subscriptions = append([]config.Subscription(nil), current.Subscriptions...)

	heading := func(s string) *widget.Label {
		return widget.NewLabelWithStyle(s, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	}
	note := func(s string) *widget.Label {
		l := widget.NewLabel(s)
		l.Wrapping = fyne.TextWrapWord
		l.Importance = widget.LowImportance
		return l
	}

	var tabs *container.AppTabs
	var topicsTab *container.TabItem

	// ===================== Tab 1: Topics =====================
	rows := container.NewVBox()
	var rebuild func()
	rebuild = func() {
		rows.Objects = nil
		if len(draft.Subscriptions) == 0 {
			rows.Add(widget.NewLabel("No topics yet. Add one below."))
		}
		for i, s := range draft.Subscriptions {
			label := widget.NewLabel(describe(s))
			label.Truncation = fyne.TextTruncateEllipsis
			remove := widget.NewButtonWithIcon("", theme.DeleteIcon(), func() {
				draft.Subscriptions = append(draft.Subscriptions[:i], draft.Subscriptions[i+1:]...)
				rebuild()
			})
			rows.Add(container.NewBorder(nil, nil, nil, remove, label))
		}
		rows.Refresh()
		if topicsTab != nil {
			topicsTab.Text = fmt.Sprintf("Topics (%d)", len(draft.Subscriptions))
			tabs.Refresh()
		}
	}

	server := widget.NewEntry()
	server.SetText(config.DefaultServer)
	topic := widget.NewEntry()
	topic.SetPlaceHolder("topic name (e.g. prod-db)")
	token := widget.NewPasswordEntry()
	token.SetPlaceHolder("Access token (tk_…)")
	user := widget.NewEntry()
	user.SetPlaceHolder("Username")
	pass := widget.NewPasswordEntry()
	pass.SetPlaceHolder("Password")

	// Only the credential fields that match the chosen method are visible.
	auth := widget.NewSelect([]string{authNone, authBearer, authBasic}, nil)
	auth.OnChanged = func(choice string) {
		token.Hide()
		user.Hide()
		pass.Hide()
		switch choice {
		case authBearer:
			token.Show()
		case authBasic:
			user.Show()
			pass.Show()
		}
	}
	auth.SetSelected(authNone)

	// Errors of the add form appear in red right under it.
	addErr := widget.NewLabel("")
	addErr.Importance = widget.DangerImportance
	addErr.Wrapping = fyne.TextWrapWord
	addErr.Hide()
	showAddErr := func(msg string) {
		addErr.SetText(msg)
		addErr.Show()
	}

	add := widget.NewButtonWithIcon("Add topic", theme.ContentAddIcon(), func() {
		addErr.Hide()
		sub := config.Subscription{
			Server: config.NormalizeServer(server.Text),
			Topic:  strings.TrimSpace(topic.Text),
		}
		switch auth.Selected {
		case authBearer:
			sub.Token = strings.TrimSpace(token.Text)
			if sub.Token == "" {
				showAddErr("enter the access token")
				return
			}
		case authBasic:
			sub.Username = strings.TrimSpace(user.Text)
			sub.Password = pass.Text
			if sub.Username == "" {
				showAddErr("enter the username")
				return
			}
		}
		if err := config.ValidateSubscription(sub); err != nil {
			showAddErr(err.Error())
			return
		}
		if containsKey(draft.Subscriptions, sub) {
			showAddErr("this topic is already in the list")
			return
		}
		draft.Subscriptions = append(draft.Subscriptions, sub)
		topic.SetText("")
		token.SetText("")
		user.SetText("")
		pass.SetText("")
		rebuild()
	})

	importBtn := widget.NewButton("Import from ntfy CLI config", func() {
		subs, err := config.ImportNtfyCLI()
		if err != nil {
			dialog.ShowError(err, win)
			return
		}
		imported := 0
		for _, s := range subs {
			if !containsKey(draft.Subscriptions, s) {
				draft.Subscriptions = append(draft.Subscriptions, s)
				imported++
			}
		}
		rebuild()
		dialog.ShowInformation("Import", fmt.Sprintf("Imported %d new topic(s).", imported), win)
	})

	topicsPane := container.NewVScroll(container.NewVBox(
		heading("Topics"),
		rows,
		importBtn,
		widget.NewSeparator(),
		heading("Add a topic"),
		widget.NewForm(
			widget.NewFormItem("Server", server),
			widget.NewFormItem("Topic", topic),
			widget.NewFormItem("Authentication", auth),
		),
		token, user, pass,
		addErr,
		add,
	))

	// ===================== Tab 2: Notifications =====================
	quietStart := widget.NewEntry()
	quietStart.SetText(draft.QuietHours.Start)
	quietEnd := widget.NewEntry()
	quietEnd.SetText(draft.QuietHours.End)

	quietOn := widget.NewCheck("Silence notifications during quiet hours", nil)
	quietOn.OnChanged = func(on bool) { // the time fields only matter while it is on
		if on {
			quietStart.Enable()
			quietEnd.Enable()
		} else {
			quietStart.Disable()
			quietEnd.Disable()
		}
	}
	quietOn.SetChecked(draft.QuietHours.Enabled)

	notifPane := container.NewVScroll(container.NewVBox(
		heading("Notifications"),
		quietOn,
		widget.NewForm(
			widget.NewFormItem("Quiet from (HH:MM)", quietStart),
			widget.NewFormItem("until (HH:MM)", quietEnd),
		),
		note("Times are 24-hour, for example 22:00 and 07:00. Urgent messages (priority 5) "+
			"always notify, even in quiet hours or Do Not Disturb. Do Not Disturb is switched "+
			"from the tray menu or the File menu, which also offers timed pauses."),
		note("When many messages arrive at once (for example after waking from sleep), they "+
			"are shown as one summary notification."),
	))

	// ===================== Tab 3: Startup & History =====================
	// Start at login. The state lives in the operating system's own autostart
	// entry, not in config.json, so it is read from there.
	startOn := widget.NewCheck("Start ntfy Desktop at login (minimized to the tray)", nil)
	startWas := false
	if autostart.Supported() {
		startWas, _ = autostart.Enabled() // on error the box simply starts unchecked
		startOn.SetChecked(startWas)
	} else {
		startOn.Disable()
	}

	labels := make([]string, len(trayStyleChoices))
	chosen := trayStyleChoices[0].label
	for i, c := range trayStyleChoices {
		labels[i] = c.label
		if c.style == draft.TrayStyle {
			chosen = c.label
		}
	}
	traySelect := widget.NewSelect(labels, nil)
	traySelect.SetSelected(chosen)

	retention := widget.NewEntry()
	retention.SetText(strconv.Itoa(draft.RetentionDays))

	generalPane := container.NewVScroll(container.NewVBox(
		heading("Startup"),
		startOn,
		note("Launches the app with the -hidden flag through the system's autostart entry."),
		widget.NewSeparator(),
		heading("Tray icon"),
		widget.NewForm(widget.NewFormItem("Style", traySelect)),
		note("Choose a light or dark glyph if the colored bell is hard to see on your panel."),
		widget.NewSeparator(),
		heading("History"),
		widget.NewForm(widget.NewFormItem("Keep history (days)", retention)),
		note("Tokens and passwords are stored unencrypted in config.json (readable only by your user account)."),
	))

	// ===================== Tabs, footer, Save =====================
	topicsTab = container.NewTabItem("Topics", topicsPane)
	tabs = container.NewAppTabs(
		topicsTab,
		container.NewTabItem("Notifications", notifPane),
		container.NewTabItem("Startup & History", generalPane),
	)

	save := widget.NewButton("Save", func() {
		days, err := strconv.Atoi(strings.TrimSpace(retention.Text))
		if err != nil || days < 1 {
			dialog.ShowError(errors.New("history retention must be a whole number of days (1 or more)"), win)
			return
		}
		draft.RetentionDays = days

		draft.QuietHours = config.QuietHours{
			Enabled: quietOn.Checked,
			Start:   strings.TrimSpace(quietStart.Text),
			End:     strings.TrimSpace(quietEnd.Text),
		}
		if !config.ValidClock(draft.QuietHours.Start) || !config.ValidClock(draft.QuietHours.End) {
			dialog.ShowError(errors.New("quiet hours must be given as HH:MM, for example 22:00 and 07:00"), win)
			return
		}

		for _, c := range trayStyleChoices {
			if c.label == traySelect.Selected {
				draft.TrayStyle = c.style
			}
		}

		if autostart.Supported() && startOn.Checked != startWas {
			var startErr error
			if startOn.Checked {
				startErr = autostart.Enable()
			} else {
				startErr = autostart.Disable()
			}
			if startErr != nil {
				dialog.ShowError(fmt.Errorf("start at login: %w", startErr), win)
				return
			}
			startWas = startOn.Checked
		}

		if err := onSave(draft); err != nil {
			dialog.ShowError(err, win)
			return
		}
		win.Close()
	})
	save.Importance = widget.HighImportance
	cancel := widget.NewButton("Cancel", win.Close)

	buttons := container.NewHBox(layout.NewSpacer(), cancel, save)
	win.SetContent(container.NewBorder(nil, buttons, nil, nil, tabs))
	win.Resize(fyne.NewSize(540, 780))
	rebuild()
	win.Show()
}

// describe is the one-line summary of a subscription in the settings list.
func describe(s config.Subscription) string {
	auth := "no auth"
	switch {
	case s.Token != "":
		auth = "token"
	case s.Username != "":
		auth = "user " + s.Username
	}
	return fmt.Sprintf("%s  ·  %s  ·  %s", s.Topic, hostOf(s.Server), auth)
}

func containsKey(subs []config.Subscription, s config.Subscription) bool {
	for _, x := range subs {
		if x.Key() == s.Key() {
			return true
		}
	}
	return false
}
