package daemon

import (
	"context"
	"strings"
	"time"

	"github.com/alicicek/llmpilot/internal/store"
)

// The notification policy (design v2): four kinds and nothing else. A heavy
// day is 0–1 banners, at most one with sound. No percentage alerts, no
// upsells, no app name in the title.
const (
	NoticeNeedsYou = "needs_you" // a wall is coming and nothing will move you
	NoticeStopped  = "stopped"   // you're at a limit
	NoticeSwitched = "switched"  // the autopilot moved you
	NoticeCantAct  = "cant_act"  // something only you can fix
)

const (
	// heldHeadsUp is how near the wall a held switch's one heads-up comes.
	heldHeadsUp = 10 * time.Minute
	// cantActEvery caps one Can't act cause to one notice a day.
	cantActEvery = 24 * time.Hour
)

// windowKey names one account's limit window: a notice "once per window"
// is once per key.
func windowKey(accountID string, reset *time.Time) string {
	if reset == nil {
		return accountID
	}
	return accountID + "|" + reset.UTC().Truncate(time.Minute).Format(time.RFC3339)
}

// noticeOnce reports whether key may fire now and marks it. every == 0
// means once ever (per daemon run, backed by the event log for windows).
func (d *Daemon) noticeOnce(key string, every time.Duration, now time.Time) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.noticed == nil {
		d.noticed = map[string]time.Time{}
	}
	if last, ok := d.noticed[key]; ok && (every == 0 || now.Sub(last) < every) {
		return false
	}
	d.noticed[key] = now
	return true
}

// loggedThisWindow is the restart-proof half of "once per window": an event
// of this kind for this account since the window opened means its notice
// already went out before the daemon restarted.
func (d *Daemon) loggedThisWindow(kind, accountID string, opened time.Time) bool {
	evs, err := d.Store.Events(500)
	if err != nil {
		return false
	}
	for _, e := range evs {
		if e.Kind == kind && e.AccountID == accountID && !e.At.Before(opened) {
			return true
		}
	}
	return false
}

// windowOpened is when the window ending at reset began.
func windowOpened(l *GlanceLimit) time.Time {
	if l == nil || l.ResetsAt == nil {
		return time.Time{}
	}
	if isWeekly(l.Kind) || l.Scope != "" {
		return l.ResetsAt.Add(-weekLength)
	}
	return l.ResetsAt.Add(-sessionLength)
}

// checkWalls runs after every poll: the Needs you heads-up and the Stopped
// notice, each once per account per window. The glance decides both, so a
// notification can never say something the menu bar doesn't.
func (d *Daemon) checkWalls(ctx context.Context, st State) {
	if st.Glance == nil {
		return
	}
	cfg, err := d.Store.Config()
	if err != nil || cfg.Notifications.Disabled {
		return
	}
	g := st.Glance
	now := time.Now()
	label := func(id string) string {
		for _, a := range st.Accounts {
			if a.ID == id {
				return a.Label
			}
		}
		return id
	}
	readyRoom := func() (string, *NoticeAction) {
		if g.Ready == "" {
			if g.ReadyAt != nil {
				return "No account has room until " + clock(*g.ReadyAt, now, time.Local) + " (" + label(g.ReadyNext) + ").", nil
			}
			if len(st.Accounts) < 2 {
				return "", nil // one account: there's no "other" to speak of
			}
			return "No other account has room.", nil
		}
		room := "it has room now"
		for _, a := range st.Accounts {
			if a.ID == g.Ready && a.Lane != nil && a.Lane.Binding != nil {
				room = pct(100-a.Lane.Binding.Percent) + " left"
				if a.Lane.Binding.ResetsAt != nil {
					room += " · resets " + clock(*a.Lane.Binding.ResetsAt, now, time.Local)
				}
			}
		}
		return label(g.Ready) + " has " + room, &NoticeAction{ID: "switch", Title: "Switch to " + label(g.Ready), Target: g.Ready}
	}

	switch g.State {
	case GlanceNeedsYou:
		wl := g.WallLimit
		if g.WallAt == nil || wl == nil {
			return
		}
		until := g.WallAt.Sub(now)
		if g.Hold != nil && until > heldHeadsUp {
			return // a held switch gets its one heads-up 10 min out
		}
		key := "needs|" + windowKey(g.AccountID, wl.ResetsAt)
		if d.loggedThisWindow(NoticeNeedsYou, g.AccountID, windowOpened(wl)) || !d.noticeOnce(key, 0, now) {
			return
		}
		title := g.Label + " hits its " + wl.Name + " in " + approx + approxDuration(until)
		body, action := readyRoom()
		if body == "" && wl.ResetsAt != nil {
			body = "It resets " + clock(*wl.ResetsAt, now, time.Local) + "."
		}
		d.appendEvent(store.Event{Kind: NoticeNeedsYou, AccountID: g.AccountID, Message: joinDot(title, body)})
		d.post(ctx, Notice{Kind: NoticeNeedsYou, AccountID: g.AccountID, Title: title, Body: body,
			Level: "time_sensitive", Sound: true, Action: action})
	case GlanceStopped:
		key := "stopped|" + windowKey(g.AccountID, g.BackAt)
		// The window the stop belongs to: the hit limit's own. With no
		// reset known there's no window to bound it — once a day, then.
		opened := now.Add(-cantActEvery)
		if g.WallLimit != nil && g.WallLimit.ResetsAt != nil {
			opened = windowOpened(g.WallLimit)
		}
		if d.loggedThisWindow(NoticeStopped, g.AccountID, opened) || !d.noticeOnce(key, 0, now) {
			return
		}
		title := g.Label + " is at its limit"
		body, action := readyRoom()
		if g.BackAt != nil {
			body = joinDot("Back at "+clock(*g.BackAt, now, time.Local), body)
		}
		d.appendEvent(store.Event{Kind: NoticeStopped, AccountID: g.AccountID, Message: joinDot(title, body)})
		d.post(ctx, Notice{Kind: NoticeStopped, AccountID: g.AccountID, Title: title, Body: body,
			Level: "active", Sound: true, Action: action})
	}
}

// noticeSwitched tells the user the autopilot moved them. The very first
// switch is a banner; every later one goes quietly to Notification Center,
// with Switch Back as its one action.
func (d *Daemon) noticeSwitched(ctx context.Context, from, to store.Account, why string) {
	level := "passive"
	if !d.switchedBefore() {
		level = "active"
	}
	d.post(ctx, Notice{
		Kind: NoticeSwitched, AccountID: to.ID,
		Title: "Switched to " + to.Label, Body: why, Level: level,
		Action: &NoticeAction{ID: "switch_back", Title: "Switch Back", Target: from.ID},
	})
}

// switchedBefore reports an earlier autopilot switch in the event log (the
// current one is already appended, so it takes two).
func (d *Daemon) switchedBefore() bool {
	evs, err := d.Store.Events(500)
	if err != nil {
		return true // unsure: stay quiet rather than banner again
	}
	n := 0
	for _, e := range evs {
		if e.Kind == "autoswitch" {
			n++
		}
	}
	return n > 1
}

// noticeCantAct sends the one notice a day a fixable problem gets.
func (d *Daemon) noticeCantAct(ctx context.Context, cause, accountID, title, body string, action *NoticeAction) {
	if !d.noticeOnce("cant|"+cause, cantActEvery, time.Now()) {
		return
	}
	d.post(ctx, Notice{Kind: NoticeCantAct, AccountID: accountID, Title: title, Body: body,
		Level: "active", Sound: true, Action: action})
}

// joinDot joins the non-empty parts with " · ".
func joinDot(parts ...string) string {
	out := parts[:0:0]
	for _, p := range parts {
		if p != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, " · ")
}
