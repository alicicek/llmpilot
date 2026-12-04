package daemon

import (
	"strings"
	"testing"
	"time"

	"github.com/alicicek/llmpilot/internal/store"
	"github.com/alicicek/llmpilot/pilotapi"
)

var gNow = time.Date(2026, 11, 2, 15, 10, 0, 0, time.UTC)

func gTime(d time.Duration) *time.Time { t := gNow.Add(d); return &t }

// gAcct builds one account: label doubles as id; buckets as (kind, pct,
// reset-in) triples via the helpers below.
func gAcct(label string, pinned bool, buckets ...store.Bucket) glanceAccount {
	return glanceAccount{
		acct: store.Account{ID: label, Label: label, Email: label + "@x.example", Pinned: pinned},
		snap: &store.UsageSnapshot{AccountID: label, AsOf: gNow, Buckets: buckets},
	}
}

func session(p float64, resetIn time.Duration) store.Bucket {
	return store.Bucket{Kind: "session", Percent: p, ResetsAt: gTime(resetIn)}
}

func weekly(p float64, resetIn time.Duration) store.Bucket {
	return store.Bucket{Kind: "weekly_all", Percent: p, ResetsAt: gTime(resetIn)}
}

func withBurn(a glanceAccount, sessionPerMin float64) glanceAccount {
	a.burn = map[string]float64{pilotapi.BucketKey("session", ""): sessionPerMin}
	return a
}

func gInputs(active string, autopilot string, accts ...glanceAccount) glanceInputs {
	return glanceInputs{
		now: gNow, loc: time.UTC,
		params:    pilotapi.ParamsFrom(pilotapi.AutopilotConfig{}),
		accounts:  accts,
		activeID:  active,
		autopilot: autopilot,
	}
}

func TestGlanceEmptyFleetIsNil(t *testing.T) {
	if g := computeGlance(gInputs("", "on")); g != nil {
		t.Fatalf("empty fleet: want nil, got %+v", g)
	}
}

func TestGlanceHandoffAnnouncesThePlannedSwitch(t *testing.T) {
	// rin at 80% burning 0.5%/min leaves at the 92% ceiling: 24 min out.
	in := gInputs("rin", "on",
		withBurn(gAcct("rin", false, session(80, 3*time.Hour), weekly(37, 4*24*time.Hour)), 0.5),
		gAcct("theo", false, session(7, 4*time.Hour), weekly(21, 5*24*time.Hour)),
	)
	g := computeGlance(in)
	if g.State != GlanceHandoff {
		t.Fatalf("state = %s, want handoff (%+v)", g.State, g)
	}
	if g.Switch == nil || g.Switch.To != "theo" {
		t.Fatalf("switch = %+v, want → theo", g.Switch)
	}
	if want := "rin → theo " + approx + "15:35"; g.Line != want {
		t.Errorf("line = %q, want %q", g.Line, want)
	}
	if g.Next == nil || g.Next.Action != "hold" || !strings.HasPrefix(g.Next.Text, "→ theo at "+approx+"15:35") {
		t.Errorf("next = %+v, want the hold line", g.Next)
	}
	if g.Icon.Glyph != "handoff" {
		t.Errorf("icon = %+v, want handoff glyph", g.Icon)
	}
	if g.Headline != "Switching to theo in "+approx+"25"+nbsp+"min" {
		t.Errorf("headline = %q, want the booked switch", g.Headline)
	}
	if g.Gauge == nil || g.Gauge.Tone != "info" {
		t.Errorf("gauge = %+v, want the booked-switch tone", g.Gauge)
	}
	if g.LinePrivate != "acct 1 → acct 2 "+approx+"15:35" {
		t.Errorf("private line = %q", g.LinePrivate)
	}
}

func TestGlanceCoveredUntilIsTheFleetRunway(t *testing.T) {
	// rin 50% at 1%/min leaves at 92% (+42 min); theo, fresh, then carries
	// to its own leave point (+92 min) and on to its wall (+100 min): rin
	// is still resting, so nothing is left to move to.
	in := gInputs("rin", "on",
		withBurn(gAcct("rin", false, session(50, 3*time.Hour)), 1),
		gAcct("theo", false, session(0, -time.Minute)),
	)
	g := computeGlance(in)
	if g.State != GlanceCovered {
		t.Fatalf("state = %s, want covered", g.State)
	}
	if g.CoveredUntil == nil {
		t.Fatalf("no runway: %+v", g)
	}
	got := g.CoveredUntil.Sub(gNow)
	if got < 130*time.Minute || got > 155*time.Minute {
		t.Errorf("runway = %v, want ≈ 142 min", got)
	}
	if !strings.HasPrefix(g.Headline, "Lasts until tonight "+approx) {
		t.Errorf("headline = %q", g.Headline)
	}
}

func TestGlanceNeedsYouWhenNothingMovesYou(t *testing.T) {
	rin := withBurn(gAcct("rin", false, session(80, 3*time.Hour)), 0.5) // wall in 40 min
	theo := gAcct("theo", false, session(7, 4*time.Hour))
	for _, tc := range []struct {
		name, autopilot string
		hold            *Hold
		wantText        string
	}{
		{"free", "free", nil, "theo is ready"},
		{"off", "off", nil, "theo is ready"},
		{"held", "on", &Hold{AccountID: "rin", Until: gNow.Add(3 * time.Hour)}, "You held the switch to theo"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := gInputs("rin", tc.autopilot, rin, theo)
			in.hold = tc.hold
			g := computeGlance(in)
			if g.State != GlanceNeedsYou {
				t.Fatalf("state = %s, want needs_you", g.State)
			}
			if g.Headline != "Runs out in "+approx+"40"+nbsp+"min" {
				t.Errorf("headline = %q", g.Headline)
			}
			if g.Next == nil || g.Next.Action != "switch" || g.Next.Target != "theo" || !strings.HasPrefix(g.Next.Text, tc.wantText) {
				t.Errorf("next = %+v", g.Next)
			}
			if g.Icon.Glyph != "text" || g.Icon.Text != "40m" {
				t.Errorf("icon = %+v", g.Icon)
			}
			if g.Line != "rin · wall "+approx+"15:50 · theo ready" {
				t.Errorf("line = %q", g.Line)
			}
			if tc.autopilot != "on" && g.Would == nil {
				t.Errorf("free/off must carry the switch it would make")
			}
			if g.Switch != nil {
				t.Errorf("nothing moves you, but Switch = %+v", g.Switch)
			}
		})
	}
}

func TestGlanceNeedsYouWithNoRoomNamesTheFirstReady(t *testing.T) {
	in := gInputs("rin", "on",
		withBurn(gAcct("rin", false, session(80, 3*time.Hour)), 0.5),
		gAcct("kai", false, session(96, 80*time.Minute)),
	)
	g := computeGlance(in)
	if g.State != GlanceNeedsYou {
		t.Fatalf("state = %s, want needs_you (no target)", g.State)
	}
	if g.Next == nil || g.Next.Action != "" || g.Next.Text != "No account has room until 16:30 (kai)." {
		t.Errorf("next = %+v", g.Next)
	}
}

func TestGlanceStopped(t *testing.T) {
	in := gInputs("rin", "unavailable",
		gAcct("rin", false, session(100, 106*time.Minute)),
		gAcct("theo", false, session(7, 4*time.Hour)),
	)
	g := computeGlance(in)
	if g.State != GlanceStopped || g.Headline != "Out until it resets" {
		t.Fatalf("got %s / %q", g.State, g.Headline)
	}
	if g.Detail != "Back at 16:56 · Claude Code waits until then on rin" {
		t.Errorf("detail = %q", g.Detail)
	}
	if g.Line != "rin at limit · back 16:56 · theo ready" {
		t.Errorf("line = %q", g.Line)
	}
	if g.Next == nil || g.Next.Label != "Switch to theo" || g.Next.Text != "theo is ready · 93% of its 5-hour limit left" {
		t.Errorf("next = %+v", g.Next)
	}
	if g.Icon.Text != "16:56" {
		t.Errorf("icon = %+v", g.Icon)
	}
}

func TestGlanceAPerModelLimitNeverStopsTheHero(t *testing.T) {
	opus := store.Bucket{Kind: "weekly_scoped", Scope: "Opus", Percent: 100, ResetsAt: gTime(48 * time.Hour)}
	in := gInputs("rin", "unavailable", gAcct("rin", false, session(30, 2*time.Hour), opus))
	if g := computeGlance(in); g.State == GlanceStopped {
		t.Fatalf("a per-model limit stopped the hero: %+v", g)
	}
}

func TestGlanceNotWatching(t *testing.T) {
	old := gAcct("rin", false, session(86, 2*time.Hour))
	old.snap.AsOf = gNow.Add(-22 * time.Minute)
	reading := gAcct("rin", false)
	reading.snap = nil
	dead := gAcct("rin", false, session(40, time.Hour))
	dead.quarantined = true
	for _, tc := range []struct {
		name   string
		in     glanceInputs
		reason string
		line   string
	}{
		{"stale", gInputs("rin", "on", old), "stale", "~ rin · 86% · as of 22m"},
		{"reading", gInputs("rin", "on", reading), "reading", "rin …"},
		{"signed out", gInputs("rin", "on", dead), "signed_out", "rin signed out"},
		{"unknown", gInputs("", "on", gAcct("rin", false)), "unknown", "llmpilot: no account"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := computeGlance(tc.in)
			if g.State != GlanceNotWatching || g.Reason != tc.reason {
				t.Fatalf("got %s/%s, want not_watching/%s", g.State, g.Reason, tc.reason)
			}
			if g.Line != tc.line {
				t.Errorf("line = %q, want %q", g.Line, tc.line)
			}
			if g.Icon.Glyph != "drained" {
				t.Errorf("icon = %+v", g.Icon)
			}
		})
	}
	in := gInputs("", "on", gAcct("rin", false))
	in.unlisted = true
	if g := computeGlance(in); g.Reason != "unlisted" || g.Next == nil || g.Next.Action != "add_account" {
		t.Errorf("unlisted: %+v", g)
	}
}

func TestGlanceFreshAndPaused(t *testing.T) {
	until := gNow.Add(18 * time.Hour)
	in := gInputs("rin", "paused", gAcct("rin", false, session(0, -time.Minute)))
	in.pausedUntil = &until
	g := computeGlance(in)
	if g.Headline != "Fresh 5-hour window" || !g.Fresh || g.Detail != "Your next message starts a full 5 hours" {
		t.Errorf("fresh: %q / %q", g.Headline, g.Detail)
	}
	if g.Line != "rin · fresh" {
		t.Errorf("line = %q", g.Line)
	}
	if g.Next == nil || g.Next.Action != "resume" || g.Next.Text != "Autopilot paused until 09:10" {
		t.Errorf("next = %+v", g.Next)
	}
	if g.Icon.Glyph != "paused" {
		t.Errorf("paused must have its own glyph: %+v", g.Icon)
	}
}

func TestGlanceSwitchBackAfterASwitch(t *testing.T) {
	in := gInputs("theo", "on",
		gAcct("rin", false, session(93, 106*time.Minute)),
		gAcct("theo", false, session(8, 4*time.Hour)),
	)
	in.recent = &SwitchReceipt{From: "rin", To: "theo", At: gNow.Add(-2 * time.Minute), BackUntil: gNow.Add(8 * time.Minute)}
	g := computeGlance(in)
	if g.Next == nil || g.Next.Action != "switch_back" || g.Next.Target != "rin" || g.Next.Text != "Switched from rin at 15:08" {
		t.Fatalf("next = %+v", g.Next)
	}
	// Ten minutes on, it's gone.
	in.now = gNow.Add(11 * time.Minute)
	if g := computeGlance(in); g.Recent != nil || (g.Next != nil && g.Next.Action == "switch_back") {
		t.Errorf("Switch Back outlived its window: %+v", g.Next)
	}
}

func TestGlanceLanes(t *testing.T) {
	in := gInputs("rin", "on",
		gAcct("rin", false, session(86, 106*time.Minute)),
		gAcct("theo", false, session(7, 4*time.Hour)),
		gAcct("kai", false, session(98, 80*time.Minute), weekly(80, 2*24*time.Hour)),
		gAcct("mara", true, session(12, 3*time.Hour), weekly(88, 3*24*time.Hour)),
		gAcct("ivy", false, session(0, -time.Minute)),
	)
	want := map[string]struct{ status, word, figure string }{
		"rin":  {"now", "Now", "86%"},
		"theo": {"ready", "Ready", "7% used"},
		"kai":  {"resting", "Resting until 16:30", "98%"},
		"mara": {"low", "Watched", "weekly 88%"},
		"ivy":  {"fresh", "Fresh", ""},
	}
	kai := in.lane(&in.accounts[2])
	if kai.Binding == nil || kai.Binding.Kind != "session" || kai.Binding.Percent != 98 {
		t.Errorf("a resting lane's meter must show the limit it rests on: %+v", kai.Binding)
	}
	for i := range in.accounts {
		a := &in.accounts[i]
		l := in.lane(a)
		w := want[a.acct.ID]
		if l.Status != w.status || l.Word != w.word || l.Figure != w.figure {
			t.Errorf("%s: got %s/%q/%q, want %s/%q/%q", a.acct.ID, l.Status, l.Word, l.Figure, w.status, w.word, w.figure)
		}
	}
}

func TestGlanceWeeklyOnlyBindsOnTheWeek(t *testing.T) {
	in := gInputs("ali", "unavailable", gAcct("ali", false, weekly(60, 52*time.Hour)))
	g := computeGlance(in)
	if g.Binding == nil || g.Binding.Kind != "weekly_all" {
		t.Fatalf("binding = %+v", g.Binding)
	}
	if g.Line != "ali · wk 60% · resets Wed" {
		t.Errorf("line = %q", g.Line)
	}
	if !strings.HasPrefix(g.Detail, "60% of the weekly limit used · resets Wed 19:10") {
		t.Errorf("detail = %q", g.Detail)
	}
}

// An idle hour says nothing about a 7-day limit: the weekly limit runs on
// the week's average, the same pace the account's forecast uses, so an idle
// account 13% from its weekly wall isn't told it's simply "Covered".
func TestGlanceWeeklyWallUsesTheWeeksPaceWhileIdle(t *testing.T) {
	// 87% used with 33.5 h to the reset: 134.5 h into the week, ≈ 0.65%/h,
	// so 100% lands ≈ 20 h from now — before the reset.
	idle := gAcct("ali", false, weekly(87, 33*time.Hour+30*time.Minute))
	idle.burn = map[string]float64{pilotapi.BucketKey("weekly_all", ""): 0}

	g := computeGlance(gInputs("ali", "on", idle))
	if g.Binding == nil || g.Binding.WallAt == nil {
		t.Fatalf("binding has no wall: %+v", g.Binding)
	}
	if until := g.Binding.WallAt.Sub(gNow); until < 19*time.Hour || until > 21*time.Hour {
		t.Errorf("wall in %v, want ≈ 20 h", until)
	}
	if g.Binding.Projected == nil || *g.Binding.Projected != 100 {
		t.Errorf("projected = %v, want 100", g.Binding.Projected)
	}
	// A wall a day away is not a "needs you": no amber, no notification.
	if g.State != GlanceCovered {
		t.Fatalf("state = %s, want covered", g.State)
	}
	if g.CoveredUntil == nil || !g.CoveredUntil.Equal(*g.WallAt) {
		t.Errorf("covered until = %v, want the wall %v", g.CoveredUntil, g.WallAt)
	}
	if g.Headline != "Runs out tomorrow "+approx+"11:00" {
		t.Errorf("headline = %q", g.Headline)
	}
	if g.Gauge == nil || g.Gauge.Tone != "warn" || g.Gauge.Left != 13 || g.Gauge.Of != "left this week" {
		t.Errorf("gauge = %+v", g.Gauge)
	}

	off := computeGlance(gInputs("ali", "off", idle))
	if off.State != GlanceCovered || off.Headline != "Runs out tomorrow "+approx+"11:00" {
		t.Errorf("autopilot off: %s %q", off.State, off.Headline)
	}

	// With an account ready to take over, the autopilot moves you before
	// that wall: it is not where the cover ends.
	fleet := computeGlance(gInputs("ali", "on", idle, gAcct("theo", false, weekly(10, 100*time.Hour))))
	if fleet.CoveredUntil != nil && fleet.WallAt != nil && fleet.CoveredUntil.Equal(*fleet.WallAt) {
		t.Errorf("a ready account must carry the cover past ali's wall: %q", fleet.Headline)
	}
}

func TestStickHoldsAFigureForTwoPolls(t *testing.T) {
	d := &Daemon{}
	p1, p2, p3 := gNow, gNow.Add(3*time.Minute), gNow.Add(6*time.Minute)
	a, b := gNow.Add(time.Hour), gNow.Add(70*time.Minute)
	if got := d.stick("k", a, p1); !got.Equal(a) {
		t.Fatalf("first value must show at once")
	}
	if got := d.stick("k", b, p1); !got.Equal(a) {
		t.Errorf("a later value on the SAME poll must not show yet")
	}
	if got := d.stick("k", b, p2); !got.Equal(b) {
		t.Errorf("a later value two polls agree on must show")
	}
	// Flapping back and forth never moves it later on one poll's word.
	if got := d.stick("k", b.Add(10*time.Minute), p3); !got.Equal(b) {
		t.Errorf("one poll's later value must not show")
	}
	if got := d.stick("k", b, p3.Add(3*time.Minute)); !got.Equal(b) {
		t.Errorf("back to the shown value clears the pending one")
	}
	// A passed figure gives way at once.
	if got := d.stick("k", a, b.Add(time.Minute)); !got.Equal(a) {
		t.Errorf("a passed figure must not stick")
	}
}

// The wall coming SOONER is news: it shows on the first poll that says so,
// and a projection drifting later every poll follows within one poll —
// never frozen (review P1: an accelerating burn kept "covered" on screen
// while the real wall was 40 min out).
func TestStickNeverHoldsBackUrgency(t *testing.T) {
	d := &Daemon{}
	shown := gNow.Add(2 * time.Hour)
	d.stick("w", shown, gNow)
	sooner := gNow.Add(45 * time.Minute)
	if got := d.stick("w", sooner, gNow.Add(3*time.Minute)); !got.Equal(sooner) {
		t.Fatalf("an earlier wall must show at once, got %v", got)
	}
	// Drifting later by a step each poll: follows one poll behind.
	t1, t2, t3 := sooner.Add(15*time.Minute), sooner.Add(30*time.Minute), sooner.Add(45*time.Minute)
	d.stick("w", t1, gNow.Add(6*time.Minute))
	if got := d.stick("w", t2, gNow.Add(9*time.Minute)); !got.Equal(t2) {
		t.Errorf("two polls both later must show the newest, got %v", got)
	}
	d.stick("w", t3, gNow.Add(12*time.Minute))
	if got := d.stick("w", t3.Add(15*time.Minute), gNow.Add(15*time.Minute)); !got.Equal(t3.Add(15 * time.Minute)) {
		t.Errorf("a steady drift must never freeze, got %v", got)
	}
}

func TestApproxDurationRounding(t *testing.T) {
	for _, tc := range []struct {
		d    time.Duration
		want string
	}{
		{8*time.Minute + 20*time.Second, "8 min"},
		{38 * time.Minute, "40 min"},
		{80 * time.Minute, "1 h 20 min"},
		{2 * time.Hour, "2 h"},
		{7*time.Hour + 20*time.Minute, "7 h"},
		{52 * time.Hour, "2 days 4 h"},
		{100 * time.Hour, "4 days"},
	} {
		if got := strings.ReplaceAll(approxDuration(tc.d), nbsp, " "); got != tc.want {
			t.Errorf("%v: got %q, want %q", tc.d, got, tc.want)
		}
	}
	if got := compactDuration(80 * time.Minute); got != "1h20m" {
		t.Errorf("compact = %q", got)
	}
}

func TestHoldWhyIsWordedForPeople(t *testing.T) {
	p := pilotapi.ParamsFrom(pilotapi.AutopilotConfig{})
	rin, kai := gAcct("rin", false, session(95, time.Hour)), gAcct("kai", false, session(96, 80*time.Minute))
	cands := []pilotapi.Candidate{rin.candidate(), kai.candidate()}
	dec := &pilotapi.Decision{From: rin.acct, Hold: true, HoldKind: "no-account-with-headroom"}
	got := holdWhy(cands, dec, p, gNow)
	if !strings.HasPrefix(got, "Couldn't switch · no other account had room until ") || !strings.HasSuffix(got, "(kai)") {
		t.Errorf("hold = %q", got)
	}
	dec = &pilotapi.Decision{From: rin.acct, Hold: true, HoldKind: "watch-only-headroom", PinnedHeadroom: store.Account{ID: "mara", Label: "mara"}}
	if got := holdWhy(cands, dec, p, gNow); got != "Couldn't switch · mara has room, but it's watched" {
		t.Errorf("watched hold = %q", got)
	}
}

// Two accounts carry each other past the first one's reset: after rin
// resets the autopilot comes back to it, so the runway is not theo's wall
// (review P1: "Covered until ≈ 21:00" while the pair covers past the horizon).
func TestRunwayComesBackToTheFirstAccountAfterItsReset(t *testing.T) {
	in := gInputs("rin", "on",
		withBurn(gAcct("rin", false, session(86, 106*time.Minute)), 0.5),
		gAcct("theo", false, session(7, 172*time.Minute)),
	)
	g := computeGlance(in)
	if g.CoveredUntil != nil && g.CoveredUntil.Sub(gNow) < 8*time.Hour {
		t.Fatalf("runway ends at %v — it never came back to rin after 16:56", g.CoveredUntil)
	}
}

// The popover's two lines (design v3 "B"): the verdict with a real time,
// and when the limit resets — a clock time and a countdown, never one alone.
func TestGaugeRunsOutWithARealTimeAndTheReset(t *testing.T) {
	// Idle at 87% with 33.5 h to the reset: the week's flat pace (no
	// rhythm known yet) puts 100% ≈ 20 h out — tomorrow morning.
	ali := gAcct("ali", false, weekly(87, 33*time.Hour+30*time.Minute))
	g := computeGlance(gInputs("ali", "off", ali))
	if g.Headline != "Runs out tomorrow "+approx+"11:00" || g.Gauge.Tone != "warn" {
		t.Fatalf("headline %q tone %q", g.Headline, g.Gauge.Tone)
	}
	if g.Gauge.Resets != "Resets Wed 00:40 · in 1"+nbsp+"day 10"+nbsp+"h" {
		t.Errorf("resets = %q", g.Gauge.Resets)
	}
	if g.Gauge.Left != 13 || g.Gauge.Of != "left this week" {
		t.Errorf("gauge = %+v", g.Gauge)
	}
}

func TestGaugeCalmLastsToTheReset(t *testing.T) {
	ali := gAcct("ali", false, weekly(30, 4*24*time.Hour))
	g := computeGlance(gInputs("ali", "off", ali))
	if g.Headline != "Lasts until it resets" || g.Gauge.Tone != "ok" || g.Gauge.Left != 70 {
		t.Fatalf("headline %q gauge %+v", g.Headline, g.Gauge)
	}
	if g.Gauge.Resets != "Resets Fri 15:10 · in 4"+nbsp+"days" {
		t.Errorf("resets = %q", g.Gauge.Resets)
	}
}

func TestGaugeStoppedNamesTheReset(t *testing.T) {
	g := computeGlance(gInputs("rin", "unavailable", gAcct("rin", false, session(100, 106*time.Minute))))
	if g.Headline != "Out until it resets" || g.Gauge == nil || g.Gauge.Left != 0 || g.Gauge.Tone != "warn" {
		t.Fatalf("headline %q gauge %+v", g.Headline, g.Gauge)
	}
	if g.Gauge.Of != "left in this 5-hour window" || g.Gauge.Resets != "Resets today 16:56 · in 1"+nbsp+"h 50"+nbsp+"min" {
		t.Errorf("gauge = %+v", g.Gauge)
	}
}

func TestGaugeIsAbsentWhileNotWatching(t *testing.T) {
	a := gAcct("ali", false, weekly(30, 4*24*time.Hour))
	a.stale = true
	if g := computeGlance(gInputs("ali", "off", a)); g.Gauge != nil {
		t.Errorf("stale numbers must not draw a gauge: %+v", g.Gauge)
	}
}

// A relay that carries Claude past the simulation's horizon says how far it
// can honestly see; "until it resets" would not say whose reset.
func TestGaugeRelayPastTheHorizon(t *testing.T) {
	in := gInputs("rin", "on",
		withBurn(gAcct("rin", false, session(50, 3*time.Hour), weekly(37, 4*24*time.Hour)), 0.4),
		gAcct("theo", false, session(7, 172*time.Minute), weekly(21, 5*24*time.Hour)),
		gAcct("kai", false, session(98, 80*time.Minute), weekly(61, 3*24*time.Hour)),
		gAcct("mara", true, session(12, 3*time.Hour), weekly(88, 2*24*time.Hour)),
	)
	g := computeGlance(in)
	if g.Headline != "Lasts 12"+nbsp+"h or more" || g.Gauge.Tone != "ok" || g.Gauge.Left != 50 {
		t.Fatalf("headline %q gauge %+v", g.Headline, g.Gauge)
	}
}

func TestWhenWords(t *testing.T) {
	loc := time.UTC // gNow is Mon 2 Nov 15:10
	for _, tc := range []struct {
		in   time.Duration
		want string
	}{
		{40 * time.Minute, "in " + approx + "40" + nbsp + "min"},
		{90 * time.Minute, "today " + approx + "16:40"},
		{5 * time.Hour, "tonight " + approx + "20:10"},
		{10 * time.Hour, "tonight " + approx + "01:10"}, // after midnight, still tonight
		{15 * time.Hour, "tomorrow " + approx + "06:10"},
		{2*24*time.Hour + 30*time.Minute, "Wed afternoon"},
		{3*24*time.Hour + 6*time.Hour, "Thu evening"},
		{29 * time.Hour, "tomorrow evening"},              // Tue 20:10
		{34*time.Hour + 50*time.Minute, "tomorrow night"}, // Wed 02:00 is Tuesday night
		{6*24*time.Hour + 17*time.Hour, "9 Nov morning"},  // next Mon 08:10: a date, not "Mon"
	} {
		if got := whenWords(gNow.Add(tc.in), gNow, loc); got != tc.want {
			t.Errorf("+%v: %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestDayClockAlwaysNamesTheDay(t *testing.T) {
	for _, tc := range []struct {
		in   time.Duration
		want string
	}{
		{90 * time.Minute, "today 16:40"},
		{13 * time.Hour, "Tue 04:10"}, // past midnight: a bare "04:10" would read as today
		{2 * 24 * time.Hour, "Wed 15:10"},
		{9 * 24 * time.Hour, "11 Nov 15:10"},
	} {
		if got := dayClock(gNow.Add(tc.in), gNow, time.UTC); got != tc.want {
			t.Errorf("+%v: %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestLastsUntil(t *testing.T) {
	if got := lastsUntil(gNow.Add(7*time.Hour+50*time.Minute), gNow, time.UTC); got != "Lasts until tonight "+approx+"23:00" {
		t.Errorf("tonight: %q", got)
	}
	if got := lastsUntil(gNow.Add(90*time.Minute), gNow, time.UTC); got != "Lasts until "+approx+"16:40" {
		t.Errorf("today: %q", got)
	}
	if got := lastsUntil(gNow.Add(12*time.Hour), gNow, time.UTC); got != "Lasts until tonight "+approx+"03:10" {
		t.Errorf("after midnight keeps its day word: %q", got)
	}
	if got := lastsUntil(gNow.Add(40*time.Minute), gNow, time.UTC); got != "Lasts "+approx+"40"+nbsp+"min more" {
		t.Errorf("within the hour: %q", got)
	}
}

// A wall is coming but another account is ready: the verdict is the
// handoff, never a calm green "lasts" over a wall.
func TestGaugeWallWithAReadyAccountIsAHandoff(t *testing.T) {
	ali := gAcct("ali", false, weekly(87, 33*time.Hour+30*time.Minute))
	theo := gAcct("theo", false, weekly(10, 100*time.Hour))
	g := computeGlance(gInputs("ali", "on", ali, theo))
	if g.Gauge == nil || g.Gauge.Tone != "info" || !strings.HasPrefix(g.Headline, "theo takes over ") {
		t.Fatalf("headline %q gauge %+v", g.Headline, g.Gauge)
	}
}

// Numbers a few minutes old say so where the popover reads them.
func TestGaugeCarriesTheAgeStamp(t *testing.T) {
	a := gAcct("ali", false, weekly(30, 4*24*time.Hour))
	a.snap.AsOf = gNow.Add(-8 * time.Minute)
	g := computeGlance(gInputs("ali", "off", a))
	if g.Gauge == nil || !strings.HasSuffix(g.Gauge.Resets, " · as of 8"+nbsp+"min ago") {
		t.Fatalf("resets = %q", g.Gauge.Resets)
	}
	if g.Gauge.Stamp != "as of 8"+nbsp+"min ago" {
		t.Fatalf("stamp = %q", g.Gauge.Stamp)
	}
}
