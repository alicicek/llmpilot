package daemon

import (
	"context"
	"testing"
	"time"

	"github.com/alicicek/llmpilot/internal/store"
)

// climb seeds account a's 5-hour history: one sample every 3 minutes up to
// now, rising perStep each time, ending at last%.
func climb(d *Daemon, now time.Time, last, perStep float64) {
	for i := 4; i >= 0; i-- {
		d.appendHistory(historyKey("a", "five_hour", ""), HistorySample{
			At: now.Add(-time.Duration(i*3) * time.Minute).UTC(), Percent: last - float64(i)*perStep,
		})
	}
}

func windowSnap(now time.Time, pct float64, resetIn time.Duration) *store.UsageSnapshot {
	reset := now.Add(resetIn)
	week := now.Add(72 * time.Hour)
	return &store.UsageSnapshot{AccountID: "a", AsOf: now.UTC(),
		Buckets: []store.Bucket{{Kind: "five_hour", Percent: pct, ResetsAt: &reset, Active: true},
			{Kind: "seven_day", Percent: 40, ResetsAt: &week}}}
}

func TestForecastsTheOpenWindowOnly(t *testing.T) {
	d := &Daemon{Store: testStore(t)}
	d.init()
	now := time.Now()
	// The weekly bucket climbs too, with a reset of its own: still never
	// forecast — fifteen minutes of burn says nothing about a week.
	for i := 4; i >= 0; i-- {
		d.appendHistory(historyKey("a", "seven_day", ""), HistorySample{
			At: now.Add(-time.Duration(i*3) * time.Minute).UTC(), Percent: 40 - float64(i)*3,
		})
	}
	// No burn yet: nothing to say.
	if got := d.forecasts("a", windowSnap(now, 50, 3*time.Hour), now); len(got) != 0 {
		t.Fatalf("forecast without a burn: %+v", got)
	}
	// 3% every 3 min = 60%/h. At 50% the wall is 50 min out, before a reset
	// 3 h away.
	climb(d, now, 50, 3)
	got := d.forecasts("a", windowSnap(now, 50, 3*time.Hour), now)
	if len(got) != 1 || got[0].Kind != "five_hour" {
		t.Fatalf("want one 5-hour forecast (never the weekly), got %+v", got)
	}
	f := got[0]
	if f.PerHour != 60 || f.WallAt == nil || !f.BeforeReset {
		t.Fatalf("forecast = %+v", f)
	}
	if d := f.WallAt.Sub(now); d < 49*time.Minute || d > 51*time.Minute {
		t.Fatalf("wall in %v, want ≈50 min", d)
	}
	// A reset sooner than the wall: no wall before it.
	if got := d.forecasts("a", windowSnap(now, 50, 20*time.Minute), now); len(got) != 1 || got[0].BeforeReset {
		t.Fatalf("a reset before the wall still warned: %+v", got)
	}
	// A full window, or a closed one: nothing.
	if got := d.forecasts("a", windowSnap(now, 100, time.Hour), now); len(got) != 0 {
		t.Fatalf("a full window was forecast: %+v", got)
	}
	if got := d.forecasts("a", windowSnap(now, 50, -time.Minute), now); len(got) != 0 {
		t.Fatalf("a closed window was forecast: %+v", got)
	}
}

func TestStateCarriesTheForecast(t *testing.T) {
	st := testStore(t)
	now := time.Now()
	if err := st.SaveSnapshot(windowSnap(now, 50, 3*time.Hour)); err != nil {
		t.Fatal(err)
	}
	d := &Daemon{Store: st}
	d.init()
	climb(d, now, 50, 3)
	s, err := d.State(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range s.Accounts {
		if a.ID == "a" && (len(a.Forecasts) != 1 || !a.Forecasts[0].BeforeReset) {
			t.Fatalf("state forecast = %+v", a.Forecasts)
		}
	}
}

// An account with no 5-hour limit is forecast on its weekly limit, from the
// week's average pace — and never on a 5-hour window it does not have.
func TestWeeklyForecastWithoutAFiveHourLimit(t *testing.T) {
	d := &Daemon{Store: testStore(t)}
	d.init()
	now := time.Now()
	reset := now.Add(4 * 24 * time.Hour) // 3 days into the week
	snap := &store.UsageSnapshot{AccountID: "a", AsOf: now.UTC(), Buckets: []store.Bucket{
		{Kind: "weekly_all", Percent: 54, ResetsAt: &reset, Active: true},
		{Kind: "weekly_scoped", Scope: "Fable", ResetsAt: &reset},
	}}
	got := d.forecasts("a", snap, now)
	if len(got) != 1 || got[0].Kind != "weekly_all" {
		t.Fatalf("want one weekly forecast, got %+v", got)
	}
	// 54% in 72 h = 0.75 %/h → 46% left lands ≈61 h out, before a reset 96 h out.
	f := got[0]
	if f.PerHour != 0.75 || f.WallAt == nil || !f.BeforeReset {
		t.Fatalf("forecast = %+v", f)
	}
	if h := f.WallAt.Sub(now).Hours(); h < 60 || h > 62 {
		t.Fatalf("wall in %.1f h, want ≈61", h)
	}
	// Too early in the week to judge: nothing.
	early := now.Add(7*24*time.Hour - 6*time.Hour)
	snap.Buckets[0].ResetsAt = &early
	if got := d.forecasts("a", snap, now); len(got) != 0 {
		t.Fatalf("forecast six hours into a week: %+v", got)
	}
}

