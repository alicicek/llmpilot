package daemon

import (
	"context"
	"time"

	"github.com/alicicek/llmpilot/internal/store"
)

// The person's working rhythm (owner 2026-11-03). Weekly limits used to be
// forecast on the week's flat average — as if Claude were used evenly
// around the clock, nights included — so one heavy afternoon moved "runs
// out" from tomorrow morning to tonight. The forecast now spreads the
// week's pace over the hours this person actually works: the share of
// their activity in each hour of the local week, from the last four weeks
// of Claude Code logs (token counts per hour only — no content), refreshed
// every half hour off the request path.

const (
	rhythmDays  = 28
	rhythmEvery = 30 * time.Minute
	// rhythmMinDays: fewer active days than this is a shape made of noise;
	// the flat average is the honest fallback.
	rhythmMinDays = 3
	// rhythmMinSpan: the history must reach back a full week, so a weekday
	// with no activity means "doesn't work then", not "not seen yet".
	rhythmMinSpan = 7
	// liveLeadFor is how long a live pace faster than the usual hour's
	// leads the forecast: you're working harder right now than you
	// normally do at this hour.
	liveLeadFor = time.Hour
)

// rhythm is each hour of the local week's share of this person's activity
// (sums to 1). Weekday 0 is Sunday, as time.Weekday counts.
type rhythm struct {
	share [7][24]float64
	loc   *time.Location
}

// rhythmFrom builds the shape from an hour×weekday token grid gathered
// over the days [from, to] (local dates); nil when there's too little
// history to mean anything. Each weekday is weighed by how many times it
// occurred in that span, so a weekday seen five times doesn't count 25%
// heavier than one seen four.
func rhythmFrom(grid [7][24]int64, activeDays int, from, to time.Time, loc *time.Location) *rhythm {
	if loc == nil {
		loc = time.Local
	}
	span := dayDiff(from, to, loc) + 1
	if activeDays < rhythmMinDays || span < rhythmMinSpan {
		return nil
	}
	var seen [7]float64
	for d := 0; d < span; d++ {
		seen[int(from.AddDate(0, 0, d).Weekday())]++
	}
	var per [7][24]float64
	total := 0.0
	for wd := range grid {
		for h := range grid[wd] {
			if seen[wd] > 0 {
				per[wd][h] = float64(grid[wd][h]) / seen[wd]
				total += per[wd][h]
			}
		}
	}
	if total <= 0 {
		return nil
	}
	r := &rhythm{loc: loc}
	for wd := range per {
		for h := range per[wd] {
			r.share[wd][h] = per[wd][h] / total
		}
	}
	return r
}

// at is the share of the week's activity in t's hour.
func (r *rhythm) at(t time.Time) float64 {
	lt := t.In(r.loc)
	return r.share[int(lt.Weekday())][lt.Hour()]
}

// weeklyRun steps a weekly limit forward from asOf to its reset, hour by
// hour: avg is the week's average pace (percent per minute), spread over
// the hours this person usually works (rh; nil = evenly); live is the live
// pace, which leads the first hour when it's faster than the usual one. It
// returns where the limit lands at its reset (capped at 100) and when it
// reaches 100% before then (nil: it doesn't).
func weeklyRun(b store.Bucket, asOf time.Time, avg, live float64, rh *rhythm) (float64, *time.Time) {
	pct := b.Percent
	reset := *b.ResetsAt
	week := float64(weekLength / time.Minute)
	// A week is 168 hour slots plus the one split at the live lead; the
	// cap only guarantees the loop ends whatever a future edit does.
	for t, steps := asOf, 0; t.Before(reset) && steps < 2*168; steps++ {
		// The slot runs to the next top of the local hour (or the reset):
		// the rhythm is kept in local hours, and in a +5:30 zone a UTC
		// hour would straddle two of them.
		loc := time.UTC
		if rh != nil {
			loc = rh.loc
		}
		lt := t.In(loc)
		end := time.Date(lt.Year(), lt.Month(), lt.Day(), lt.Hour()+1, 0, 0, 0, loc)
		if end.After(reset) {
			end = reset
		}
		rate := avg
		if rh != nil {
			rate = avg * week * rh.at(t) / 60
		}
		if lead := asOf.Add(liveLeadFor); live > rate && t.Before(lead) {
			// The lead covers the first hour only: split the slot there.
			if lead.Before(end) {
				end = lead
			}
			rate = live
		}
		mins := end.Sub(t).Minutes()
		if rate > 0 && pct+rate*mins >= 100 {
			w := t.Add(time.Duration((100 - pct) / rate * float64(time.Minute)))
			return 100, &w
		}
		pct += rate * mins
		t = end
	}
	if pct > 100 {
		pct = 100
	}
	return pct, nil
}

// rhythmLoop refreshes the rhythm now and every half hour until ctx ends.
func (d *Daemon) rhythmLoop(ctx context.Context) {
	t := time.NewTicker(rhythmEvery)
	defer t.Stop()
	for {
		d.refreshRhythm()
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func (d *Daemon) refreshRhythm() {
	now := time.Now()
	// Exactly rhythmDays days, today included: four of every weekday.
	cutoff := now.UTC().AddDate(0, 0, -(rhythmDays - 1)).Format("2006-01-02")
	s, err := d.scanAnalytics(cutoff)
	if err != nil {
		d.Log.Warn("rhythm: scan", "err", err)
		return
	}
	var r *rhythm
	if from, perr := time.ParseInLocation("2006-01-02", s.firstDay, time.Local); perr == nil {
		r = rhythmFrom(s.hourWeekday, s.activeDays, from, now, time.Local)
	}
	d.mu.Lock()
	d.rhythm = r
	d.mu.Unlock()
}

// currentRhythm is the last refreshed rhythm (nil before the first scan).
func (d *Daemon) currentRhythm() *rhythm {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.rhythm
}
