package daemon

import (
	"reflect"
	"testing"
	"time"

	"github.com/alicicek/llmpilot/internal/store"
)

func scoped(scope string, p float64, resetIn time.Duration) store.Bucket {
	return store.Bucket{Kind: "weekly_scoped", Scope: scope, Percent: p, ResetsAt: gTime(resetIn)}
}

// Every limit gets a row, in Anthropic's order whatever order the read
// came in, each with its own figure and reset.
func TestLimitRowsListEveryLimitInAnthropicsOrder(t *testing.T) {
	in := gInputs("rin", "on",
		gAcct("rin", false, scoped("Fable", 72.9, 4*24*time.Hour), weekly(70, 4*24*time.Hour), session(12, 106*time.Minute)),
	)
	got := in.lane(&in.accounts[0]).Limits
	want := []LaneLimit{
		{Kind: "session", Name: "5-hour", Used: 12, Figure: "12%", Resets: "resets today 16:56"},
		{Kind: "weekly_all", Name: "Weekly", Used: 70, Figure: "70%", Resets: "resets Fri 15:10"},
		{Kind: "weekly_scoped", Scope: "Fable", Name: "Fable", Used: 72.9, Figure: "72%", Resets: "resets Fri 15:10"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("rows =\n%+v\nwant\n%+v", got, want)
	}
}

// An account with no 5-hour limit has no 5-hour row: the row follows what
// Anthropic lists, account by account.
func TestLimitRowsOmitALimitTheAccountDoesNotHave(t *testing.T) {
	in := gInputs("rin", "on", gAcct("rin", false, weekly(70, 4*24*time.Hour), scoped("Fable", 72, 4*24*time.Hour)))
	for _, r := range in.lane(&in.accounts[0]).Limits {
		if r.Kind == "session" {
			t.Fatalf("a weekly-only account grew a 5-hour row: %+v", r)
		}
	}
}

// A limit whose reset has passed since the last read gives no figure: the
// old percentage is history and what's been used since is unread. The row
// says "reset" and since when; the lane keeps the age of the read.
func TestLimitRowsPastTheirResetClaimNoFigure(t *testing.T) {
	idle := gAcct("idle", false, session(98, -30*time.Hour), weekly(54, -43*time.Hour), scoped("Fable", 94, 2*24*time.Hour))
	idle.snap.AsOf = gNow.Add(-65 * time.Hour)
	idle.stale = true
	in := gInputs("rin", "on", gAcct("rin", false, weekly(70, 4*24*time.Hour)), idle)
	l := in.lane(&in.accounts[1])
	want := []LaneLimit{
		{Kind: "session", Name: "5-hour", Used: 0, Figure: "reset", Resets: "since Sun 09:10"},
		{Kind: "weekly_all", Name: "Weekly", Used: 0, Figure: "reset", Resets: "since Sat 20:10"},
		{Kind: "weekly_scoped", Scope: "Fable", Name: "Fable", Used: 94, Figure: "94%", Resets: "resets Wed 15:10"},
	}
	if !reflect.DeepEqual(l.Limits, want) {
		t.Fatalf("rows =\n%+v\nwant\n%+v", l.Limits, want)
	}
	if l.Status != "stale" || l.Word != "as of 2"+nbsp+"d ago" {
		t.Errorf("lane = %s/%q, want stale with the age stamp", l.Status, l.Word)
	}
}

// Even with every limit reset, a stale lane keeps its age stamp and stays
// not ready: rows that say "reset" are not a fresh read.
func TestAStaleLaneWithEveryLimitResetKeepsItsAge(t *testing.T) {
	idle := gAcct("idle", false, weekly(54, -43*time.Hour), scoped("Fable", 94, -44*time.Hour))
	idle.snap.AsOf = gNow.Add(-65 * time.Hour)
	idle.stale = true
	in := gInputs("rin", "on", gAcct("rin", false, weekly(70, 4*24*time.Hour)), idle)
	l := in.lane(&in.accounts[1])
	if l.Status != "stale" || l.Word != "as of 2"+nbsp+"d ago" {
		t.Fatalf("lane = %s/%q, want stale · as of 2 d ago", l.Status, l.Word)
	}
	for _, r := range l.Limits {
		if r.Figure != "reset" || r.Used != 0 {
			t.Errorf("%s claims a figure past its reset: %+v", r.Name, r)
		}
	}
	if l.Ready {
		t.Error("a stale account must not turn ready because its limits reset")
	}
}

// A 5-hour limit with no window open has no reset time: it reads "not
// started" at 0%, a live fact, not a reset.
func TestLimitRowsAClosedFiveHourWindowIsNotStarted(t *testing.T) {
	a := gAcct("theo", false, store.Bucket{Kind: "session", Percent: 0}, weekly(21, 5*24*time.Hour))
	in := gInputs("rin", "on", gAcct("rin", false, weekly(70, 4*24*time.Hour)), a)
	got := in.lane(&in.accounts[1]).Limits[0]
	want := LaneLimit{Kind: "session", Name: "5-hour", Used: 0, Figure: "0%", Resets: "not started"}
	if got != want {
		t.Fatalf("row = %+v, want %+v", got, want)
	}
}

// A rejected sign-in lists no limits: its last numbers must never sit
// beside "Sign-in expired" looking current.
func TestASignedOutAccountListsNoLimits(t *testing.T) {
	out := gAcct("out", false, session(98, 2*time.Hour), weekly(54, 3*24*time.Hour))
	out.quarantined = true
	in := gInputs("rin", "on", gAcct("rin", false, weekly(70, 4*24*time.Hour)), out)
	l := in.lane(&in.accounts[1])
	if l.Status != "signed_out" || len(l.Limits) != 0 {
		t.Fatalf("lane = %s with rows %+v, want signed_out and none", l.Status, l.Limits)
	}
}

// A limit llmpilot has never heard of still gets a row, after the known
// ones, under its wire name: new kinds render, never error.
func TestLimitRowsKeepAnUnknownKind(t *testing.T) {
	a := gAcct("rin", false, store.Bucket{Kind: "mango_daily", Percent: 3, ResetsAt: gTime(6 * time.Hour)}, weekly(70, 4*24*time.Hour))
	in := gInputs("rin", "on", a)
	rows := in.lane(&in.accounts[0]).Limits
	if len(rows) != 2 || rows[0].Name != "Weekly" || rows[1].Name != "mango daily" || rows[1].Figure != "3%" {
		t.Fatalf("rows = %+v", rows)
	}
}

// A reset more than a week back gets a date: "Wed" alone would read as
// this week's.
func TestPastDayClock(t *testing.T) {
	cases := []struct {
		ago  time.Duration
		want string
	}{
		{3 * time.Hour, "today 12:10"},
		{43 * time.Hour, "Sat 20:10"},
		{20 * 24 * time.Hour, "13 Oct"},
	}
	for _, c := range cases {
		if got := pastDayClock(gNow.Add(-c.ago), gNow, time.UTC); got != c.want {
			t.Errorf("%v ago = %q, want %q", c.ago, got, c.want)
		}
	}
}

// The gauge names the limit it draws, so a surface listing every limit can
// mark the one the verdict is about.
func TestGaugeNamesItsLimit(t *testing.T) {
	in := gInputs("rin", "off", withBurn(gAcct("rin", false, session(80, 3*time.Hour), weekly(37, 4*24*time.Hour)), 0.5))
	g := computeGlance(in)
	if g.Gauge == nil || g.Gauge.Kind != "session" || g.Gauge.Scope != "" {
		t.Fatalf("gauge = %+v, want the 5-hour limit named", g.Gauge)
	}
}

// Anthropic stamps a model's weekly reset a second before the week's own.
// Both rows name the same minute.
func TestLimitRowsRoundAResetToTheMinute(t *testing.T) {
	early := gNow.Add(-43*time.Hour - 500*time.Millisecond)
	ahead := gNow.Add(4*24*time.Hour - 500*time.Millisecond)
	a := gAcct("rin", false,
		store.Bucket{Kind: "weekly_all", Percent: 70, ResetsAt: gTime(4 * 24 * time.Hour)},
		store.Bucket{Kind: "weekly_scoped", Scope: "Fable", Percent: 72, ResetsAt: &ahead},
		store.Bucket{Kind: "weekly_scoped", Scope: "Opus", Percent: 9, ResetsAt: &early})
	in := gInputs("rin", "on", a)
	rows := in.lane(&in.accounts[0]).Limits
	if rows[0].Resets != "resets Fri 15:10" || rows[1].Resets != "resets Fri 15:10" {
		t.Fatalf("open rows = %q / %q, want the same minute", rows[0].Resets, rows[1].Resets)
	}
	if rows[2].Resets != "since Sat 20:10" {
		t.Fatalf("past row = %q, want since Sat 20:10", rows[2].Resets)
	}
}
