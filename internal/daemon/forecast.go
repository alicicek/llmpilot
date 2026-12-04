package daemon

import (
	"math"
	"time"

	"github.com/alicicek/llmpilot/internal/store"
	"github.com/alicicek/llmpilot/pilotapi"
)

// BucketForecast is an open 5-hour window's pace, from the same live burn
// the autopilot switches on: percent per hour, and when it reaches 100% at
// that pace. Only the 5-hour window is forecast — a fifteen-minute burn
// stretched over a week would promise a wall that will not come.
type BucketForecast struct {
	Kind    string  `json:"kind"`
	Scope   string  `json:"scope,omitempty"`
	PerHour float64 `json:"per_hour"`
	// WallAt is when the window reaches 100% at this pace; nil when the pace
	// is too slow to reach it at all.
	WallAt *time.Time `json:"wall_at,omitempty"`
	// BeforeReset is whether WallAt lands before the window resets.
	BeforeReset bool `json:"before_reset,omitempty"`
}

const (
	// weekLength is the weekly limit's window.
	weekLength = 7 * 24 * time.Hour
	// weeklyMinElapsed is how much of a week must have passed before its
	// average pace means anything.
	weeklyMinElapsed = 12 * time.Hour
)

// forecasts projects an account's open 5-hour windows. Nothing when the
// burn is not yet known (it needs a quarter hour of polls) or the window is
// already full.
func (d *Daemon) forecasts(accountID string, snap *store.UsageSnapshot, now time.Time) []BucketForecast {
	if snap == nil {
		return nil
	}
	if pilotapi.NoFiveHourLimit(snap) {
		return weeklyForecasts(snap, now, d.currentRhythm())
	}
	var out []BucketForecast
	for _, b := range snap.Buckets {
		if (b.Kind != "session" && b.Kind != "five_hour") || b.ResetsAt == nil || !b.ResetsAt.After(now) || b.Percent >= 100 {
			continue
		}
		rate, ok := d.burnRate(accountID, b.Kind, b.Scope, now)
		if !ok {
			continue
		}
		f := BucketForecast{Kind: b.Kind, Scope: b.Scope, PerHour: math.Round(rate*60*10) / 10}
		if dur, ok := pilotapi.TimeToWall(b.Percent, rate); ok {
			wall := snap.AsOf.Add(dur).Truncate(time.Minute)
			f.WallAt = &wall
			f.BeforeReset = wall.Before(*b.ResetsAt)
		}
		out = append(out, f)
	}
	return out
}

// weeklyForecasts is the pace of an account with no 5-hour limit (verified
// accounts on some plans): its weekly limit is the only wall. The week's
// average pace — usage so far over the time since the week began — needs no
// poll history and does not swing with one busy hour.
func weeklyForecasts(snap *store.UsageSnapshot, now time.Time, rh *rhythm) []BucketForecast {
	var out []BucketForecast
	for _, b := range snap.Buckets {
		if b.Kind != "weekly_all" && b.Kind != "seven_day" {
			continue
		}
		if b.ResetsAt == nil || !b.ResetsAt.After(now) || b.Percent <= 0 || b.Percent >= 100 {
			continue
		}
		perMin, ok := weeklyPace(b, snap.AsOf)
		if !ok {
			continue
		}
		f := BucketForecast{Kind: b.Kind, Scope: b.Scope, PerHour: math.Round(perMin*60*100) / 100}
		// The same forecast the glance draws: the week's pace over the
		// hours this person works. The live pace isn't in it — this runs
		// for every account, and only the active one is burning.
		if _, wall := weeklyRun(b, snap.AsOf, perMin, 0, rh); wall != nil {
			w := wall.Truncate(time.Minute)
			f.WallAt, f.BeforeReset = &w, true
		}
		out = append(out, f)
	}
	return out
}
