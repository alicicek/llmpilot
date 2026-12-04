package daemon

import (
	"math"
	"testing"
	"time"

	"github.com/alicicek/llmpilot/internal/store"
)

// officeHours is someone who only works weekdays 09:00–18:00 UTC.
func officeHours(t *testing.T) *rhythm {
	t.Helper()
	var grid [7][24]int64
	for wd := 1; wd <= 5; wd++ {
		for h := 9; h < 18; h++ {
			grid[wd][h] = 1000
		}
	}
	to := time.Date(2026, 11, 2, 12, 0, 0, 0, time.UTC)
	r := rhythmFrom(grid, 20, to.AddDate(0, 0, -27), to, time.UTC)
	if r == nil {
		t.Fatal("rhythm from a full month of office hours must exist")
	}
	return r
}

func TestRhythmNeedsEnoughHistory(t *testing.T) {
	var grid [7][24]int64
	grid[1][10] = 500
	to := time.Date(2026, 11, 2, 12, 0, 0, 0, time.UTC)
	month := to.AddDate(0, 0, -27)
	if rhythmFrom(grid, 2, month, to, time.UTC) != nil {
		t.Error("two active days is noise, not a rhythm")
	}
	if rhythmFrom(grid, 5, to.AddDate(0, 0, -5), to, time.UTC) != nil {
		t.Error("six days of history: an empty weekday means 'not seen yet', not 'never works then'")
	}
	if rhythmFrom([7][24]int64{}, 30, month, to, time.UTC) != nil {
		t.Error("no tokens, no rhythm")
	}
	r := rhythmFrom(grid, 3, to.AddDate(0, 0, -6), to, time.UTC)
	sum := 0.0
	for wd := range r.share {
		for h := range r.share[wd] {
			sum += r.share[wd][h]
		}
	}
	if math.Abs(sum-1) > 1e-9 {
		t.Errorf("shares sum to %v, want 1", sum)
	}
}

// Without a rhythm the run is the old straight line: same wall as
// percent ÷ pace.
func TestWeeklyRunFlatMatchesTheStraightLine(t *testing.T) {
	b := weekly(87, 33*time.Hour+30*time.Minute)
	avg, _ := weeklyPace(b, gNow)
	land, wall := weeklyRun(b, gNow, avg, 0, nil)
	if wall == nil || land != 100 {
		t.Fatalf("land %v wall %v", land, wall)
	}
	want := gNow.Add(time.Duration(13 / avg * float64(time.Minute)))
	if d := wall.Sub(want); d < -time.Minute || d > time.Minute {
		t.Errorf("wall %v, straight line %v", wall, want)
	}
}

// The point of the rhythm: nights and weekends burn nothing, so the wall
// lands inside working hours — later than the round-the-clock line.
func TestWeeklyRunSkipsHoursYouDontWork(t *testing.T) {
	r := officeHours(t)
	now := time.Date(2026, 11, 2, 21, 0, 0, 0, time.UTC) // Mon 21:00, off hours
	reset := now.Add(60 * time.Hour)
	b := store.Bucket{Kind: "weekly_all", Percent: 90, ResetsAt: &reset}
	avg, _ := weeklyPace(b, now)
	_, flat := weeklyRun(b, now, avg, 0, nil)
	_, wall := weeklyRun(b, now, avg, 0, r)
	if flat == nil || wall == nil {
		t.Fatalf("flat %v rhythm %v", flat, wall)
	}
	if !wall.After(*flat) {
		t.Errorf("rhythm wall %v should be after the flat %v: the night burns nothing", wall, flat)
	}
	if h := wall.Hour(); wall.Weekday() == time.Saturday || wall.Weekday() == time.Sunday || h < 9 || h >= 18 {
		t.Errorf("wall %v lands outside working hours", wall)
	}
}

// Working harder than usual right now pulls the wall in — for the first
// hour only, then the usual rhythm takes over again.
func TestWeeklyRunLiveLeadsTheFirstHour(t *testing.T) {
	r := officeHours(t)
	now := time.Date(2026, 11, 3, 10, 0, 0, 0, time.UTC) // Tue 10:00, working
	reset := now.Add(30 * time.Hour)
	b := store.Bucket{Kind: "weekly_all", Percent: 96, ResetsAt: &reset}
	avg, _ := weeklyPace(b, now)
	_, usual := weeklyRun(b, now, avg, 0, r)
	_, hot := weeklyRun(b, now, avg, 4.0/60, r) // 4% an hour: out in an hour
	if usual == nil || hot == nil || !hot.Before(*usual) {
		t.Fatalf("hot %v should be before usual %v", hot, usual)
	}
	if d := hot.Sub(now); d < 59*time.Minute || d > 61*time.Minute {
		t.Errorf("4%% left at 4%%/h: out in %v, want ≈ 1 h", d)
	}
	// 8% left: the hot hour burns 4%, then the usual ≈ 2.5%/h office pace
	// takes the rest — ≈ 2.6 h, not the 2 h a lead that never ends gives.
	b8 := store.Bucket{Kind: "weekly_all", Percent: 92, ResetsAt: &reset}
	avg8, _ := weeklyPace(b8, now)
	_, hot8 := weeklyRun(b8, now, avg8, 4.0/60, r)
	if hot8 == nil || hot8.Sub(now) < 2*time.Hour+15*time.Minute || hot8.Sub(now) > 3*time.Hour {
		t.Errorf("8%% left, hot first hour: out in %v, want ≈ 2.6 h", hot8.Sub(now))
	}
	// A live pace slower than the usual hour changes nothing.
	_, slow := weeklyRun(b, now, avg, 0.0001, r)
	if slow == nil || !slow.Equal(*usual) {
		t.Errorf("slow live %v vs usual %v", slow, usual)
	}
}

func TestWeeklyRunLandsUnderTheLimit(t *testing.T) {
	b := weekly(30, 4*24*time.Hour)
	avg, _ := weeklyPace(b, gNow)
	land, wall := weeklyRun(b, gNow, avg, 0, officeHours(t))
	if wall != nil || land >= 100 || land <= 30 {
		t.Errorf("land %v wall %v", land, wall)
	}
}

// The glance speaks the rhythm's answer: a weekly-only account in the
// evening, with office hours, runs out tomorrow during work — not tonight.
func TestGlanceUsesTheRhythm(t *testing.T) {
	now := time.Date(2026, 11, 2, 19, 0, 0, 0, time.UTC) // Mon 19:00
	reset := now.Add(48 * time.Hour)
	a := glanceAccount{
		acct:   store.Account{ID: "ali", Label: "ali"},
		snap:   &store.UsageSnapshot{AccountID: "ali", AsOf: now, Buckets: []store.Bucket{{Kind: "weekly_all", Percent: 95, ResetsAt: &reset}}},
		rhythm: officeHours(t),
	}
	in := gInputs("ali", "off", a)
	in.now = now
	g := computeGlance(in)
	if g.WallAt == nil || g.WallAt.Weekday() != time.Tuesday || g.WallAt.Hour() < 9 || g.WallAt.Hour() >= 18 {
		t.Fatalf("wall = %v, want Tuesday working hours", g.WallAt)
	}
	if len(g.Headline) < 18 || g.Headline[:18] != "Runs out tomorrow " {
		t.Errorf("headline = %q", g.Headline)
	}
}

// A weekday seen five times in the span mustn't outweigh one seen four:
// each is weighed per occurrence.
func TestRhythmWeighsEachWeekdayPerOccurrence(t *testing.T) {
	to := time.Date(2026, 11, 2, 12, 0, 0, 0, time.UTC) // a Monday
	from := to.AddDate(0, 0, -28)                       // 29 days: Monday seen 5 times
	var grid [7][24]int64
	grid[1][10] = 5 * 100 // Monday 10:00, 100 a time, 5 Mondays
	grid[2][10] = 4 * 100 // Tuesday 10:00, 100 a time, 4 Tuesdays
	r := rhythmFrom(grid, 9, from, to, time.UTC)
	if r == nil {
		t.Fatal("no rhythm")
	}
	if math.Abs(r.share[1][10]-r.share[2][10]) > 1e-9 {
		t.Errorf("Mon %v vs Tue %v: the same habit must weigh the same", r.share[1][10], r.share[2][10])
	}
}

// Slots follow local hours: in a +5:30 zone, an hour of work 10:00–11:00
// local is one slot, not two halves of UTC hours.
func TestWeeklyRunSlotsAreLocalHours(t *testing.T) {
	ist := time.FixedZone("IST", 5*3600+30*60)
	var grid [7][24]int64
	for wd := 0; wd < 7; wd++ {
		grid[wd][10] = 100 // only ever 10:00–11:00 local
	}
	to := time.Date(2026, 11, 2, 12, 0, 0, 0, ist)
	r := rhythmFrom(grid, 28, to.AddDate(0, 0, -27), to, ist)
	now := time.Date(2026, 11, 3, 9, 0, 0, 0, ist) // Tue 09:00 local
	reset := now.Add(5 * 24 * time.Hour)
	b := store.Bucket{Kind: "weekly_all", Percent: 99, ResetsAt: &reset}
	avg, _ := weeklyPace(b, now)
	_, wall := weeklyRun(b, now, avg, 0, r)
	if wall == nil {
		t.Fatal("no wall")
	}
	if lt := wall.In(ist); lt.Hour() != 10 {
		t.Errorf("wall %v: use only happens 10:00–11:00 local", lt)
	}
}
