package daemon

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/alicicek/llmpilot/internal/store"
	"github.com/alicicek/llmpilot/pilotapi"
)

type notification struct{ title, body string }

// walls runs the post-poll notice check on the daemon's current state.
func walls(t *testing.T, d *Daemon) {
	t.Helper()
	st, err := d.State(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	d.checkWalls(context.Background(), st)
}

// wallDaemon is a two-account fleet on "a": a's 5-hour window at pct, its
// pace climbing 0.5%/min over the last 12 minutes, resetting resetIn from
// now; b ready at 10%. No engine — the autopilot is unavailable, so a wall
// coming needs the user.
func wallDaemon(t *testing.T, pct float64, resetIn time.Duration) (*Daemon, *[]Notice) {
	t.Helper()
	st := testStore(t)
	now := time.Now()
	reset := now.Add(resetIn).UTC()
	bReset := now.Add(4 * time.Hour).UTC()
	for id, b := range map[string]store.Bucket{
		"a": {Kind: "session", Percent: pct, ResetsAt: &reset},
		"b": {Kind: "session", Percent: 10, ResetsAt: &bReset},
	} {
		if err := st.SaveSnapshot(&store.UsageSnapshot{AccountID: id, AsOf: now.UTC(), Buckets: []store.Bucket{b}}); err != nil {
			t.Fatal(err)
		}
	}
	var got []Notice
	d := &Daemon{
		Store:  st,
		Active: func(context.Context) string { return "a" },
		Notify: func(_ context.Context, n Notice) { got = append(got, n) },
	}
	d.init()
	if pct < 100 {
		for i, ago := range []time.Duration{12, 8, 4, 0} {
			d.appendHistory(historyKey("a", "session", ""), HistorySample{At: now.Add(-ago * time.Minute), Percent: pct - 6 + float64(i)*2})
		}
	}
	return d, &got
}

func TestNeedsYouOncePerWindow(t *testing.T) {
	d, got := wallDaemon(t, 80, 3*time.Hour) // wall in 40 min
	walls(t, d)
	walls(t, d)
	if len(*got) != 1 {
		t.Fatalf("notices = %+v, want exactly one", *got)
	}
	n := (*got)[0]
	if n.Kind != NoticeNeedsYou || n.Level != "time_sensitive" || !n.Sound || n.AccountID != "a" {
		t.Errorf("notice = %+v", n)
	}
	if n.Title != "a hits its 5-hour limit in "+approx+"40"+nbsp+"min" {
		t.Errorf("title = %q", n.Title)
	}
	if !strings.HasPrefix(n.Body, "b has 90% left") || n.Action == nil || n.Action.ID != "switch" || n.Action.Target != "b" {
		t.Errorf("body/action = %q %+v", n.Body, n.Action)
	}
	if strings.Contains(n.Title, "llmpilot") {
		t.Errorf("the title is the fact, never the app name: %q", n.Title)
	}
	// A restart forgets the in-memory mark; the event log remembers.
	d2 := &Daemon{Store: d.Store, Active: d.Active, Notify: d.Notify}
	d2.init()
	d2.history = d.history
	walls(t, d2)
	if len(*got) != 1 {
		t.Fatalf("a restart re-sent the window's notice: %+v", *got)
	}
}

func TestNeedsYouSilentWhenWarningsOff(t *testing.T) {
	d, got := wallDaemon(t, 80, 3*time.Hour)
	if err := d.Store.SaveConfig(store.Config{Notifications: store.NotificationsConfig{Disabled: true}}); err != nil {
		t.Fatal(err)
	}
	walls(t, d)
	if len(*got) != 0 {
		t.Fatalf("limit warnings off still sent: %+v", *got)
	}
}

func TestNoNoticeWhileTheAutopilotHasIt(t *testing.T) {
	d, got := wallDaemon(t, 80, 3*time.Hour)
	d.Pilot = fakePolicy{params: pilotapi.ParamsFrom(pilotapi.AutopilotConfig{})}
	d.Switch = func(context.Context, string) error { return nil }
	walls(t, d)
	if len(*got) != 0 {
		t.Fatalf("the autopilot will move the user, but a notice went out: %+v", *got)
	}
	// Held: the autopilot won't — but the one heads-up waits for the last
	// 10 minutes.
	d.hold = &Hold{AccountID: "a", Until: time.Now().Add(3 * time.Hour)}
	walls(t, d)
	if len(*got) != 0 {
		t.Fatalf("a held switch got its heads-up 40 min early: %+v", *got)
	}
	d2, got2 := wallDaemon(t, 96, 3*time.Hour) // wall in 8 min
	d2.Pilot, d2.Switch = d.Pilot, d.Switch
	d2.hold = &Hold{AccountID: "a", Until: time.Now().Add(3 * time.Hour)}
	walls(t, d2)
	if len(*got2) != 1 || (*got2)[0].Kind != NoticeNeedsYou {
		t.Fatalf("held, 8 min out: want the one heads-up, got %+v", *got2)
	}
}

func TestStoppedOncePerWindow(t *testing.T) {
	d, got := wallDaemon(t, 100, 106*time.Minute)
	walls(t, d)
	walls(t, d)
	if len(*got) != 1 {
		t.Fatalf("notices = %+v, want one", *got)
	}
	n := (*got)[0]
	if n.Kind != NoticeStopped || n.Title != "a is at its limit" || n.Level != "active" || !n.Sound {
		t.Errorf("notice = %+v", n)
	}
	if !strings.HasPrefix(n.Body, "Back at ") || !strings.Contains(n.Body, "b has 90% left") {
		t.Errorf("body = %q", n.Body)
	}
	evs, _ := d.Store.Events(0)
	walls := 0
	for _, e := range evs {
		if e.Kind == NoticeStopped {
			walls++
		}
	}
	if walls != 1 {
		t.Errorf("a wall must be logged once for the track record, got %d", walls)
	}
}

func TestSwitchedFirstBannerThenQuiet(t *testing.T) {
	d, _, _ := pilotDaemon(t, nil)
	var got []Notice
	d.Notify = func(_ context.Context, n Notice) { got = append(got, n) }
	d.maybeRotate(context.Background())
	d.lastSwitch = time.Time{}
	d.Active = func(context.Context) string { return "a" }
	d.maybeRotate(context.Background())
	if len(got) != 2 {
		t.Fatalf("notices = %+v, want two switches", got)
	}
	if got[0].Level != "active" || got[1].Level != "passive" {
		t.Errorf("levels = %s, %s; want the first a banner, later ones quiet", got[0].Level, got[1].Level)
	}
	for _, n := range got {
		if n.Kind != NoticeSwitched || n.Title != "Switched to b" || n.Sound ||
			n.Action == nil || n.Action.ID != "switch_back" || n.Action.Target != "a" {
			t.Errorf("switched notice = %+v", n)
		}
	}
}

func TestCantActOncePerCausePerDay(t *testing.T) {
	d, _ := wallDaemon(t, 10, 3*time.Hour)
	var got []Notice
	d.Notify = func(_ context.Context, n Notice) { got = append(got, n) }
	for i := 0; i < 3; i++ {
		d.noticeCantAct(context.Background(), "signin|b", "b", "b's sign-in expired", "x", nil)
	}
	d.noticeCantAct(context.Background(), "signin|a", "a", "a's sign-in expired", "x", nil)
	if len(got) != 2 {
		t.Fatalf("notices = %+v, want one per cause", got)
	}
	d.mu.Lock()
	d.noticed["cant|signin|b"] = time.Now().Add(-25 * time.Hour)
	d.mu.Unlock()
	d.noticeCantAct(context.Background(), "signin|b", "b", "b's sign-in expired", "x", nil)
	if len(got) != 3 {
		t.Fatalf("a day later the cause may notify again: %+v", got)
	}
}

// The warning names the limit that stops Claude — never a per-model limit
// whose wall happens to come first (review P2).
func TestNeedsYouNamesTheStoppingLimit(t *testing.T) {
	d, got := wallDaemon(t, 80, 3*time.Hour) // 5-hour wall in 40 min
	now := time.Now()
	reset := now.Add(3 * time.Hour).UTC()
	week := now.Add(3 * 24 * time.Hour).UTC()
	if err := d.Store.SaveSnapshot(&store.UsageSnapshot{AccountID: "a", AsOf: now.UTC(), Buckets: []store.Bucket{
		{Kind: "session", Percent: 80, ResetsAt: &reset},
		{Kind: "weekly_scoped", Scope: "Fable", Percent: 95, ResetsAt: &week},
	}}); err != nil {
		t.Fatal(err)
	}
	for i, ago := range []time.Duration{12, 8, 4, 0} {
		d.appendHistory(historyKey("a", "weekly_scoped", "Fable"), HistorySample{At: now.Add(-ago * time.Minute), Percent: 89 + float64(i)*2})
	}
	walls(t, d)
	if len(*got) != 1 || !strings.HasPrefix((*got)[0].Title, "a hits its 5-hour limit") {
		t.Fatalf("notice = %+v, want the 5-hour limit named", *got)
	}
}

// soloWallDaemon is wallDaemon with only account "a" registered: no other
// account exists to have (or not have) room.
func soloWallDaemon(t *testing.T, pct float64, resetIn time.Duration) (*Daemon, *[]Notice) {
	t.Helper()
	d, got := wallDaemon(t, pct, resetIn)
	if err := d.Store.SaveAccounts([]store.Account{{ID: "a", Label: "a", Email: "a@example.dev"}}); err != nil {
		t.Fatal(err)
	}
	return d, got
}

// With one account, "No other account has room" speaks of an account that
// doesn't exist: the notice says when the limit resets instead.
func TestSoloNoticesSayWhenItResets(t *testing.T) {
	d, got := soloWallDaemon(t, 80, 3*time.Hour)
	walls(t, d)
	if len(*got) != 1 {
		t.Fatalf("notices = %+v", *got)
	}
	if n := (*got)[0]; !strings.HasPrefix(n.Body, "It resets ") || strings.Contains(n.Body, "account") || n.Action != nil {
		t.Errorf("needs-you body = %q action %+v", n.Body, n.Action)
	}

	d, got = soloWallDaemon(t, 100, 106*time.Minute)
	walls(t, d)
	if len(*got) != 1 {
		t.Fatalf("notices = %+v", *got)
	}
	if n := (*got)[0]; !strings.HasPrefix(n.Body, "Back at ") || strings.Contains(n.Body, "·") {
		t.Errorf("stopped body = %q, want just when it's back", n.Body)
	}
}
