package daemon

import (
	"fmt"
	"math"
	"strings"
	"time"
)

// Copy mechanics for every glance string (copy deck §2): projections carry
// "≈" and round to what they can honestly know; measured moments (a reset)
// are exact clock times. Numbers and units are joined with a no-break
// space so "40 min" never wraps apart.
const nbsp = " "

// approx is the "≈ " prefix, held to its figure.
const approx = "≈" + nbsp

// roundEstimate snaps a projected duration to its honest precision: exact
// under 10 min, then 5 min, 10 min under 6 h, hours under a day, and
// hours (then days) beyond.
func roundEstimate(d time.Duration) time.Duration {
	switch {
	case d < 0:
		return 0
	case d < 10*time.Minute:
		return d.Round(time.Minute)
	case d < time.Hour:
		return d.Round(5 * time.Minute)
	case d < 6*time.Hour:
		return d.Round(10 * time.Minute)
	case d < 3*24*time.Hour:
		return d.Round(time.Hour)
	default:
		return d.Round(24 * time.Hour)
	}
}

// approxDuration renders a projected duration: "8 min", "40 min",
// "1 h 20 min", "7 h", "2 days 4 h", "4 days" (without the "≈").
func approxDuration(d time.Duration) string {
	d = roundEstimate(d)
	m := int(d.Minutes())
	if m < 1 {
		m = 1
	}
	switch {
	case m < 60:
		return fmt.Sprintf("%d"+nbsp+"min", m)
	case m < 24*60:
		h, rest := m/60, m%60
		if rest == 0 {
			return fmt.Sprintf("%d"+nbsp+"h", h)
		}
		return fmt.Sprintf("%d"+nbsp+"h %d"+nbsp+"min", h, rest)
	default:
		days, h := m/(24*60), m%(24*60)/60
		unit := "days"
		if days == 1 {
			unit = "day"
		}
		if h == 0 || days > 3 {
			return fmt.Sprintf("%d"+nbsp+"%s", days, unit)
		}
		return fmt.Sprintf("%d"+nbsp+"%s %d"+nbsp+"h", days, unit, h)
	}
}

// compactDuration is the status line and menu bar form: "8m", "40m",
// "1h20m", "7h", "2d4h". The one place units drop their space (§2).
func compactDuration(d time.Duration) string {
	d = roundEstimate(d)
	m := int(d.Minutes())
	if m < 1 {
		m = 1
	}
	switch {
	case m < 60:
		return fmt.Sprintf("%dm", m)
	case m < 24*60:
		if m%60 == 0 {
			return fmt.Sprintf("%dh", m/60)
		}
		return fmt.Sprintf("%dh%dm", m/60, m%60)
	default:
		days, h := m/(24*60), m%(24*60)/60
		if h == 0 || days > 3 {
			return fmt.Sprintf("%dd", days)
		}
		return fmt.Sprintf("%dd%dh", days, h)
	}
}

// roundClock snaps a projected moment to the precision its distance from
// now allows, so a figure only moves when the projection really moved.
func roundClock(t, now time.Time) time.Time {
	d := t.Sub(now)
	if d < 0 {
		return now.Truncate(time.Minute)
	}
	step := time.Minute
	switch {
	case d < 10*time.Minute:
	case d < time.Hour:
		step = 5 * time.Minute
	case d < 6*time.Hour:
		step = 10 * time.Minute
	default:
		step = time.Hour
	}
	return t.Round(step)
}

// clock renders an exact moment (a reset): "16:56" within a day, "Fri 02:46"
// within a week, "7 Nov 02:46" beyond — 24-hour, leading zero.
func clock(t, now time.Time, loc *time.Location) string {
	t = t.In(loc)
	switch d := t.Sub(now); {
	case d < 24*time.Hour:
		return t.Format("15:04")
	case d < 7*24*time.Hour:
		return t.Format("Mon 15:04")
	default:
		return t.Format("2 Jan 15:04")
	}
}

// shortClock is the status line's reset form: the time within a day, the
// weekday beyond it ("resets Wed").
func shortClock(t, now time.Time, loc *time.Location) string {
	if t.Sub(now) < 24*time.Hour {
		return t.In(loc).Format("15:04")
	}
	return t.In(loc).Format("Mon")
}

// approxClock renders a projected moment, already rounded by roundClock:
// "15:30" within a day; past a day, no minute precision — the weekday only.
func approxClock(t, now time.Time, loc *time.Location) string {
	if t.Sub(now) < 24*time.Hour {
		return t.In(loc).Format("15:04")
	}
	return t.In(loc).Format("Mon")
}

// ago is the one stale stamp: "4 min ago", "2 h ago", "3 d ago".
func ago(t, now time.Time) string {
	d := now.Sub(t)
	switch {
	case d < time.Hour:
		m := int(d.Minutes())
		if m < 1 {
			m = 1
		}
		return fmt.Sprintf("%d"+nbsp+"min ago", m)
	case d < 24*time.Hour:
		return fmt.Sprintf("%d"+nbsp+"h ago", int(d.Hours()))
	default:
		return fmt.Sprintf("%d"+nbsp+"d ago", int(d.Hours()/24))
	}
}

// agoCompact is the status line's stale stamp: "4m", "2h", "3d".
func agoCompact(t, now time.Time) string {
	d := now.Sub(t)
	switch {
	case d < time.Hour:
		return fmt.Sprintf("%dm", max(1, int(d.Minutes())))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	default:
		return fmt.Sprintf("%dd", int(d.Hours()/24))
	}
}

// pct renders a measured percentage: whole numbers, no space, never "≈".
func pct(p float64) string {
	return fmt.Sprintf("%.0f%%", math.Floor(p))
}

// limitName names a limit the way people say it: "5-hour limit", "weekly
// limit", "Fable weekly limit". Unknown kinds fall back to their wire name
// with the underscores taken out.
func limitName(kind, scope string) string {
	switch kind {
	case "session", "five_hour":
		return "5-hour limit"
	case "weekly_all", "seven_day":
		return "weekly limit"
	case "weekly_scoped":
		if scope != "" {
			return scope + " weekly limit"
		}
		return "model weekly limit"
	}
	if scope != "" {
		return scope + " limit"
	}
	return strings.ReplaceAll(kind, "_", " ") + " limit"
}

// limitShort is the status line's limit token: "" for the 5-hour window
// (it is the default subject), "wk" for weekly, the model name lowercased
// for a per-model limit.
func limitShort(kind, scope string) string {
	switch kind {
	case "session", "five_hour":
		return ""
	case "weekly_all", "seven_day":
		return "wk"
	}
	if scope != "" {
		return strings.ToLower(scope)
	}
	return strings.ReplaceAll(kind, "_", " ")
}

// spoken turns a visible string into what VoiceOver reads: "≈" is "about",
// no-break spaces are spaces, and unit shorthands are words.
func spoken(s string) string {
	r := strings.NewReplacer(
		approx, "about ", "≈", "about", nbsp, " ",
		" min", " minutes", " h ", " hours ", "→", "to",
	)
	out := r.Replace(s)
	if strings.HasSuffix(out, " h") {
		out = strings.TrimSuffix(out, " h") + " hours"
	}
	return out
}
