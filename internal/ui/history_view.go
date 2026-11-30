package ui

import (
	"context"
	"fmt"
	"image/color"
	"log"
	"net/url"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/Damien-Darkh/ntfy-desktop-go/internal/actions"
	"github.com/Damien-Darkh/ntfy-desktop-go/internal/config"
	"github.com/Damien-Darkh/ntfy-desktop-go/internal/health"
	"github.com/Damien-Darkh/ntfy-desktop-go/internal/store"
)

// listEntry is one row of the message list: a day header or a message.
type listEntry struct {
	header string // day label such as "Today"; only used when msg < 0
	msg    int    // index into HistoryView.msgs, or -1 for a day header
}

// rowHeights are the row heights of the list in pixels.
type rowHeights struct {
	full    float32 // message row with three lines
	compact float32 // message row with two lines
	header  float32 // day header row
}

// HistoryView is the main window content: a topic sidebar with a connection
// status, and a message list with search, filters and day headers.
//
// widget.List is virtualized: only the visible rows exist as widgets, so a
// long history costs little memory.
//
// All methods must be called on the UI goroutine (inside fyne.Do from others).
type HistoryView struct {
	// OnChanged is called after the read state or the message list changed,
	// so the tray can update its unread count.
	OnChanged func()
	// OnToggleDND is called when the Do Not Disturb button is pressed.
	OnToggleDND func()
	// OnCompactChange is called after the row density was switched.
	OnCompactChange func(compact bool)

	win fyne.Window
	st  *store.Store

	subs     []config.Subscription
	selected *store.TopicKey // nil means "all topics"
	msgs     []store.Message // what the list currently shows, newest first
	entries  []listEntry     // msgs with day headers in between
	unread   map[store.TopicKey]int
	compact  bool

	rowH    rowHeights
	heights map[int]float32 // item heights set explicitly on the list

	search     *searchEntry
	unreadOnly *widget.Check
	density    *widget.Button
	dndPill    *widget.Button
	conn       *widget.Label
	empty      *widget.Label
	list       *widget.List
	sidebar    *widget.List
	content    fyne.CanvasObject
}

// NewHistoryView builds the view. Call SetSubscriptions once the config is known.
func NewHistoryView(win fyne.Window, st *store.Store) *HistoryView {
	h := &HistoryView{
		win:     win,
		st:      st,
		unread:  make(map[store.TopicKey]int),
		heights: make(map[int]float32),
		rowH:    measureRows(),
	}

	// Search field with a clear button; Esc clears it as well.
	h.search = newSearchEntry(h.ClearSearch)
	h.search.SetPlaceHolder("Search messages…")
	clearBtn := widget.NewButtonWithIcon("", theme.CancelIcon(), h.ClearSearch)
	clearBtn.Importance = widget.LowImportance
	clearBtn.Hide()
	h.search.ActionItem = clearBtn
	h.search.OnChanged = func(text string) {
		if text == "" {
			clearBtn.Hide()
		} else {
			clearBtn.Show()
		}
		h.Reload()
	}

	h.unreadOnly = widget.NewCheck("Unread only", func(bool) { h.Reload() })

	h.density = widget.NewButton("3-Line", func() {
		h.SetCompact(!h.compact)
		if h.OnCompactChange != nil {
			h.OnCompactChange(h.compact)
		}
	})

	h.dndPill = widget.NewButton("", func() {
		if h.OnToggleDND != nil {
			h.OnToggleDND()
		}
	})
	h.SetDND(false, "")

	h.conn = widget.NewLabel("⚪ No topics yet")
	h.conn.Truncation = fyne.TextTruncateEllipsis

	h.empty = widget.NewLabel("")
	h.empty.Alignment = fyne.TextAlignCenter

	// Message list.
	h.list = widget.NewList(
		func() int { return len(h.entries) },
		func() fyne.CanvasObject { return newMessageRow() },
		func(id widget.ListItemID, obj fyne.CanvasObject) {
			if id >= len(h.entries) {
				return
			}
			row := obj.(*messageRow)
			e := h.entries[id]
			if e.msg < 0 {
				row.setHeader(e.header)
				return
			}
			row.set(h.msgs[e.msg], h.compact)
		},
	)
	h.list.OnSelected = func(id widget.ListItemID) {
		h.list.UnselectAll() // so the same message can be clicked again
		h.openEntry(id)
	}

	// Topic sidebar: row 0 is "All topics", then one row per subscription.
	h.sidebar = widget.NewList(
		func() int { return len(h.subs) + 1 },
		func() fyne.CanvasObject { return newTopicRow() },
		func(id widget.ListItemID, obj fyne.CanvasObject) {
			name, unread := h.sidebarEntry(id)
			obj.(*topicRow).set(name, unread, h.isSidebarSelected(id))
		},
	)
	h.sidebar.OnSelected = func(id widget.ListItemID) {
		if id == 0 || id-1 >= len(h.subs) {
			h.selected = nil
		} else {
			s := h.subs[id-1]
			h.selected = &store.TopicKey{Server: s.Server, Topic: s.Topic}
		}
		h.Reload()
	}

	markRead := widget.NewButtonWithIcon("Mark all read", theme.ConfirmIcon(), h.MarkAllRead)
	right := container.NewHBox(h.unreadOnly, markRead, h.density, h.dndPill)
	top := container.NewBorder(nil, nil, nil, right, h.search)
	main := container.NewBorder(top, nil, nil, nil,
		container.NewStack(h.list, container.NewCenter(h.empty)))

	sidebarPane := container.NewBorder(nil, container.NewVBox(widget.NewSeparator(), h.conn), nil, nil, h.sidebar)

	split := container.NewHSplit(sidebarPane, main)
	split.Offset = 0.26
	h.content = split

	h.sidebar.Select(0)
	return h
}

// Content returns the widget tree to put into the window.
func (h *HistoryView) Content() fyne.CanvasObject { return h.content }

// SetSubscriptions updates the sidebar after the config changed. The filter
// goes back to "All topics" so the selection can never point at a removed topic.
func (h *HistoryView) SetSubscriptions(subs []config.Subscription) {
	h.subs = subs
	h.selected = nil
	h.sidebar.Refresh()
	h.sidebar.Select(0)
	h.Reload()
}

// SetConnection shows the connection status at the bottom of the sidebar.
func (h *HistoryView) SetConnection(s health.Status) {
	icon := "⚪"
	switch s.State {
	case health.Connected:
		icon = "🟢"
	case health.Reconnecting:
		icon = "🟠"
	case health.AuthError:
		icon = "🔴"
	}
	h.conn.SetText(icon + " " + s.Text)
}

// SetDND updates the Do Not Disturb button. detail is shown after the label,
// for example "until 15:30".
func (h *HistoryView) SetDND(active bool, detail string) {
	if active {
		text := "🟠 Do Not Disturb"
		if detail != "" {
			text += " · " + detail
		}
		h.dndPill.SetText(text)
		h.dndPill.Importance = widget.WarningImportance
	} else {
		h.dndPill.SetText("🟢 Notifications active")
		h.dndPill.Importance = widget.LowImportance
	}
	h.dndPill.Refresh()
}

// SetCompact switches between three-line and two-line message rows.
func (h *HistoryView) SetCompact(compact bool) {
	h.compact = compact
	if compact {
		h.density.SetText("2-Line")
	} else {
		h.density.SetText("3-Line")
	}
	h.Reload()
}

// FocusSearch puts the cursor into the search field.
func (h *HistoryView) FocusSearch() { h.win.Canvas().Focus(h.search) }

// ClearSearch empties the search field and takes the focus out of it.
func (h *HistoryView) ClearSearch() {
	if h.search.Text != "" {
		h.search.SetText("")
	}
	h.win.Canvas().Unfocus()
}

// Reload re-queries the database using the current search text and filters.
func (h *HistoryView) Reload() {
	f := store.Filter{Query: h.search.Text, UnreadOnly: h.unreadOnly.Checked, Limit: 1000}
	if h.selected != nil {
		f.Server, f.Topic = h.selected.Server, h.selected.Topic
	}
	msgs, err := h.st.List(f)
	if err != nil {
		log.Printf("load history: %v", err)
		return
	}
	h.msgs = msgs
	h.entries = buildEntries(msgs, time.Now())
	h.applyHeights()
	h.list.Refresh()

	if len(msgs) == 0 {
		h.empty.SetText(h.emptyText())
		h.empty.Show()
	} else {
		h.empty.Hide()
	}
	h.RefreshCounts()
}

// applyHeights gives day headers and compact rows their own heights. Rows with
// the default (three-line) height need no entry, which keeps this cheap.
func (h *HistoryView) applyHeights() {
	for id, e := range h.entries {
		want := h.rowH.full
		switch {
		case e.msg < 0:
			want = h.rowH.header
		case h.compact:
			want = h.rowH.compact
		}
		cur, known := h.heights[id]
		if (!known && want == h.rowH.full) || (known && cur == want) {
			continue
		}
		h.list.SetItemHeight(id, want)
		h.heights[id] = want
	}
}

// RefreshCounts updates the unread numbers in the sidebar.
func (h *HistoryView) RefreshCounts() {
	counts, err := h.st.UnreadByTopic()
	if err != nil {
		log.Printf("unread counts: %v", err)
		return
	}
	h.unread = counts
	h.sidebar.Refresh()
}

// MarkAllRead marks the messages of the selected topic (or all topics) as read.
func (h *HistoryView) MarkAllRead() {
	var server, topic string
	if h.selected != nil {
		server, topic = h.selected.Server, h.selected.Topic
	}
	h.markRead(server, topic)
}

// MarkEverythingRead marks every message as read, whatever is selected.
func (h *HistoryView) MarkEverythingRead() { h.markRead("", "") }

func (h *HistoryView) markRead(server, topic string) {
	if err := h.st.MarkAllRead(server, topic); err != nil {
		dialog.ShowError(err, h.win)
		return
	}
	h.Reload()
	h.changed()
}

func (h *HistoryView) changed() {
	if h.OnChanged != nil {
		h.OnChanged()
	}
}

// openEntry marks a message as read and shows its details. Day headers do nothing.
func (h *HistoryView) openEntry(id widget.ListItemID) {
	if id < 0 || id >= len(h.entries) {
		return
	}
	e := h.entries[id]
	if e.msg < 0 {
		return
	}
	m := h.msgs[e.msg]

	if !m.Read {
		if err := h.st.MarkRead(m.ID); err != nil {
			log.Printf("mark read: %v", err)
		} else {
			h.msgs[e.msg].Read = true
			h.list.RefreshItem(id)
			h.RefreshCounts()
			h.changed()
		}
	}
	h.showDetail(m)
}

// showDetail opens the message dialog: priority, full text, the message's own
// buttons (link and actions) and the Copy / Delete tools.
func (h *HistoryView) showDetail(m store.Message) {
	emojis, rest := SplitTags(m.Tags)

	title := m.Title
	if title == "" {
		title = m.Topic
	}
	if emojis != "" {
		title = emojis + " " + title
	}

	meta := fmt.Sprintf("%s · %s · priority %d",
		m.Topic, time.Unix(m.Timestamp, 0).Format("02 Jan 2006 15:04"), m.Priority)
	if len(rest) > 0 {
		meta += " · " + strings.Join(rest, " · ")
	}
	metaLabel := widget.NewLabel(meta)
	metaLabel.Importance = widget.LowImportance
	metaLabel.Wrapping = fyne.TextWrapWord

	// The priority is spelled out, so it never depends on a color alone.
	badgeText, badgeImportance := priorityName(m.Priority)
	badge := widget.NewLabel(badgeText)
	badge.Importance = badgeImportance
	badge.TextStyle = fyne.TextStyle{Bold: true}
	head := container.NewBorder(nil, nil, nil, badge, metaLabel)

	body := widget.NewLabel(m.Body)
	body.Wrapping = fyne.TextWrapWord
	scroll := container.NewVScroll(body)

	var d *dialog.CustomDialog

	var buttons []fyne.CanvasObject
	if m.ClickURL != "" {
		buttons = append(buttons, widget.NewButton("Open link", func() { h.openURL(m.ClickURL) }))
	}
	for _, act := range actions.Usable(m.ActionsJSON) {
		if b := h.actionButton(act); b != nil {
			b.Importance = widget.HighImportance
			buttons = append(buttons, b)
		}
	}

	copyBtn := widget.NewButtonWithIcon("Copy text", theme.ContentCopyIcon(), func() {
		fyne.CurrentApp().Clipboard().SetContent(m.Body)
		dialog.ShowInformation("Copied", "Message text copied to clipboard.", h.win)
	})
	deleteBtn := widget.NewButtonWithIcon("Delete", theme.DeleteIcon(), func() {
		if err := h.st.Delete(m.ID); err != nil {
			dialog.ShowError(err, h.win)
			return
		}
		d.Hide()
		h.Reload()
		h.changed()
	})
	deleteBtn.Importance = widget.DangerImportance
	buttons = append(buttons, container.NewHBox(copyBtn, deleteBtn))

	content := container.NewBorder(head, container.NewVBox(buttons...), nil, nil, scroll)
	d = dialog.NewCustom(title, "Close", content, h.win)
	d.Resize(fyne.NewSize(480, 360))
	d.Show()
}

// priorityName spells out a priority and picks a text color for it.
func priorityName(p int) (string, widget.Importance) {
	switch p {
	case 5:
		return "Urgent (5)", widget.DangerImportance
	case 4:
		return "High (4)", widget.WarningImportance
	case 3:
		return "Default (3)", widget.MediumImportance
	case 2:
		return "Low (2)", widget.LowImportance
	case 1:
		return "Min (1)", widget.LowImportance
	}
	return fmt.Sprintf("Priority %d", p), widget.MediumImportance
}

// openURL opens a message's click URL in the default browser or mail client.
// Only http, https and mailto are allowed; a notification must not be able to
// launch arbitrary local handlers.
func (h *HistoryView) openURL(raw string) {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https" && u.Scheme != "mailto") {
		dialog.ShowInformation("Link not opened",
			"Only http, https and mailto links can be opened from here:\n"+raw, h.win)
		return
	}
	if err := fyne.CurrentApp().OpenURL(u); err != nil {
		dialog.ShowError(err, h.win)
	}
}

// actionButton builds the button for one ntfy action ("view" opens a URL,
// "http" sends a request after a confirmation).
func (h *HistoryView) actionButton(a actions.Action) *widget.Button {
	label := a.Label
	if label == "" {
		label = a.Action
	}
	switch a.Action {
	case "view":
		return widget.NewButton(label, func() { h.openURL(a.URL) })
	case "http":
		return widget.NewButton(label, func() { h.confirmHTTP(a) })
	}
	return nil
}

// confirmHTTP asks before sending the request of an "http" action. Anyone who
// can publish to a topic can attach such a button, and the button's label says
// nothing about where the request goes, so the real method and URL are shown.
// The request itself runs in a goroutine so the window stays responsive.
func (h *HistoryView) confirmHTTP(a actions.Action) {
	label := a.Label
	if label == "" {
		label = "http"
	}
	request := widget.NewLabel(a.EffectiveMethod() + " " + a.URL)
	request.TextStyle = fyne.TextStyle{Monospace: true}
	request.Wrapping = fyne.TextWrapBreak
	content := container.NewVBox(widget.NewLabel("Send this request?"), request)

	confirm := dialog.NewCustomConfirm("Run action: "+label, "Yes", "Cancel", content, func(ok bool) {
		if !ok {
			return
		}
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			status, err := a.Run(ctx)

			fyne.Do(func() {
				if err != nil {
					dialog.ShowError(err, h.win)
					return
				}
				dialog.ShowInformation("Action sent", "The server answered "+status+".", h.win)
			})
		}()
	}, h.win)
	confirm.Show()
}

func (h *HistoryView) emptyText() string {
	switch {
	case len(h.subs) == 0:
		return "No topics yet.\nOpen File → Settings to add one."
	case h.search.Text != "" || h.unreadOnly.Checked:
		return "No messages match."
	default:
		return "No messages yet."
	}
}

// sidebarEntry returns the name and unread count shown in sidebar row id.
func (h *HistoryView) sidebarEntry(id int) (name string, unread int) {
	if id == 0 {
		total := 0
		for _, n := range h.unread {
			total += n
		}
		return "All topics", total
	}
	if id-1 >= len(h.subs) {
		return "", 0
	}
	s := h.subs[id-1]
	name = s.Topic
	if h.multiServer() {
		name += " (" + hostOf(s.Server) + ")"
	}
	return name, h.unread[store.TopicKey{Server: s.Server, Topic: s.Topic}]
}

// isSidebarSelected reports whether sidebar row id is the active filter.
func (h *HistoryView) isSidebarSelected(id int) bool {
	if id == 0 {
		return h.selected == nil
	}
	if id-1 >= len(h.subs) || h.selected == nil {
		return false
	}
	s := h.subs[id-1]
	return h.selected.Server == s.Server && h.selected.Topic == s.Topic
}

// multiServer reports whether the subscriptions span more than one server, in
// which case the sidebar shows the server name next to the topic.
func (h *HistoryView) multiServer() bool {
	for _, s := range h.subs {
		if s.Server != h.subs[0].Server {
			return true
		}
	}
	return false
}

func hostOf(server string) string {
	if u, err := url.Parse(server); err == nil && u.Host != "" {
		return u.Host
	}
	return server
}

// buildEntries inserts a day header ("Today", "Yesterday", "Earlier") before
// the first message of each day group. msgs must be sorted newest first.
func buildEntries(msgs []store.Message, now time.Time) []listEntry {
	var out []listEntry
	last := ""
	for i, m := range msgs {
		if g := dayGroup(m.Timestamp, now); g != last {
			out = append(out, listEntry{header: g, msg: -1})
			last = g
		}
		out = append(out, listEntry{msg: i})
	}
	return out
}

// dayGroup names the day a message belongs to, in local time.
func dayGroup(ts int64, now time.Time) string {
	t := time.Unix(ts, 0).In(now.Location())
	ty, tm, td := t.Date()
	ny, nm, nd := now.Date()
	if ty == ny && tm == nm && td == nd {
		return "Today"
	}
	yy, ym, yd := now.AddDate(0, 0, -1).Date()
	if ty == yy && tm == ym && td == yd {
		return "Yesterday"
	}
	return "Earlier"
}

// ---------------------------------------------------------------------------
// Search field that handles Esc.
// ---------------------------------------------------------------------------

// searchEntry is a text field that calls onEscape when Esc is pressed.
type searchEntry struct {
	widget.Entry
	onEscape func()
}

func newSearchEntry(onEscape func()) *searchEntry {
	e := &searchEntry{onEscape: onEscape}
	e.ExtendBaseWidget(e)
	return e
}

// TypedKey implements fyne.Focusable.
func (e *searchEntry) TypedKey(ev *fyne.KeyEvent) {
	if ev.Name == fyne.KeyEscape && e.onEscape != nil {
		e.onEscape()
		return
	}
	e.Entry.TypedKey(ev)
}

// ---------------------------------------------------------------------------
// One row of the message list.
// ---------------------------------------------------------------------------

// messageRow is a custom widget with two faces: a message (a colored bar on the
// left, a title line with badges, a text line and a meta line) or a day header.
// Unread messages have a bold title.
type messageRow struct {
	widget.BaseWidget
	bar    *canvas.Rectangle
	title  *widget.Label
	action *widget.Label // "⚡ Action" when the message has buttons
	prio   *widget.Label // URGENT / HIGH
	body   *widget.Label
	meta   *widget.Label
	header *widget.Label

	content   *fyne.Container
	headerBox *fyne.Container
}

func newMessageRow() *messageRow {
	r := &messageRow{
		bar:    canvas.NewRectangle(color.Transparent),
		title:  widget.NewLabel(""),
		action: widget.NewLabel("⚡ Action"),
		prio:   widget.NewLabel(""),
		body:   widget.NewLabel(""),
		meta:   widget.NewLabel(""),
		header: widget.NewLabel(""),
	}
	r.bar.SetMinSize(fyne.NewSize(6, 0))
	r.title.Truncation = fyne.TextTruncateEllipsis
	r.body.Truncation = fyne.TextTruncateEllipsis
	r.meta.Truncation = fyne.TextTruncateEllipsis
	r.meta.Importance = widget.LowImportance
	r.action.Importance = widget.LowImportance
	r.prio.TextStyle = fyne.TextStyle{Bold: true}
	r.header.TextStyle = fyne.TextStyle{Bold: true}
	r.header.Importance = widget.LowImportance
	r.action.Hide()
	r.prio.Hide()

	titleLine := container.NewBorder(nil, nil, nil, container.NewHBox(r.action, r.prio), r.title)
	text := container.NewVBox(titleLine, r.body, r.meta)
	r.content = container.NewBorder(nil, nil, r.bar, nil, text)
	r.headerBox = container.NewPadded(r.header)
	r.headerBox.Hide()

	r.ExtendBaseWidget(r)
	return r
}

// CreateRenderer implements fyne.Widget.
func (r *messageRow) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(container.NewStack(r.content, r.headerBox))
}

// measureRows measures the three row heights from a throw-away row.
func measureRows() rowHeights {
	p := newMessageRow()
	full := p.MinSize().Height
	p.body.Hide()
	compact := p.MinSize().Height
	p.body.Show()
	p.setHeader("Today")
	return rowHeights{full: full, compact: compact, header: p.MinSize().Height}
}

// setHeader turns the row into a day header.
func (r *messageRow) setHeader(text string) {
	r.header.SetText(strings.ToUpper(text))
	r.content.Hide()
	r.headerBox.Show()
	r.Refresh()
}

// set fills the row from a stored message. In compact mode the text line is hidden.
func (r *messageRow) set(m store.Message, compact bool) {
	r.headerBox.Hide()
	r.content.Show()

	emojis, rest := SplitTags(m.Tags)
	title := m.Title
	if title == "" {
		title = m.Topic
	}
	if emojis != "" {
		title = emojis + " " + title
	}
	r.title.TextStyle = fyne.TextStyle{Bold: !m.Read}
	r.title.SetText(title)
	r.title.Refresh()

	if compact {
		r.body.Hide()
	} else {
		// One-line preview: newlines and repeated spaces collapsed.
		r.body.SetText(strings.Join(strings.Fields(m.Body), " "))
		r.body.Show()
	}

	meta := m.Topic + " · " + timeLabel(m.Timestamp)
	if len(rest) > 0 {
		meta += " · " + strings.Join(rest, ", ")
	}
	r.meta.SetText(meta)

	// Text badges, so priority and actions are never carried by color alone.
	if len(actions.Usable(m.ActionsJSON)) > 0 {
		r.action.Show()
	} else {
		r.action.Hide()
	}
	switch {
	case m.Priority >= 5:
		r.prio.SetText("URGENT")
		r.prio.Importance = widget.DangerImportance
		r.prio.Show()
	case m.Priority == 4:
		r.prio.SetText("HIGH")
		r.prio.Importance = widget.WarningImportance
		r.prio.Show()
	default:
		r.prio.Hide()
	}
	r.prio.Refresh()

	r.bar.FillColor = priorityColor(m.Priority, m.Read)
	r.bar.Refresh()
	r.Refresh()
}

// priorityColor picks the colour of the row's left bar. High priorities are
// always coloured; normal and low ones only show a bar while unread.
func priorityColor(priority int, read bool) color.Color {
	switch {
	case priority >= 5:
		return ColorPriority5
	case priority == 4:
		return ColorPriority4
	case read:
		return color.Transparent
	case priority <= 2:
		return ColorPriorityLow
	default:
		return ColorPriority3
	}
}

// timeLabel shows only the time for today, the date and time for this year,
// and just the date for older messages.
func timeLabel(ts int64) string {
	t := time.Unix(ts, 0)
	now := time.Now()
	switch {
	case t.Year() == now.Year() && t.YearDay() == now.YearDay():
		return t.Format("15:04")
	case t.Year() == now.Year():
		return t.Format("02 Jan 15:04")
	default:
		return t.Format("02 Jan 2006")
	}
}

// ---------------------------------------------------------------------------
// One row of the topic sidebar.
// ---------------------------------------------------------------------------

// topicRow shows the topic name on the left (bold while selected) and the
// unread count on the right in grey, like "alerts            (2)".
type topicRow struct {
	widget.BaseWidget
	name  *widget.Label
	count *widget.Label
}

func newTopicRow() *topicRow {
	r := &topicRow{
		name:  widget.NewLabel("a fairly long topic name"),
		count: widget.NewLabel(""),
	}
	r.name.Truncation = fyne.TextTruncateEllipsis
	r.count.Importance = widget.LowImportance
	r.ExtendBaseWidget(r)
	return r
}

// CreateRenderer implements fyne.Widget.
func (r *topicRow) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(container.NewBorder(nil, nil, nil, r.count, r.name))
}

// set fills the row. An unread count of zero shows no number.
func (r *topicRow) set(name string, unread int, selected bool) {
	r.name.TextStyle = fyne.TextStyle{Bold: selected}
	r.name.SetText(name)
	r.name.Refresh()
	if unread > 0 {
		r.count.SetText(fmt.Sprintf("(%d)", unread))
	} else {
		r.count.SetText("")
	}
}
