package daemon

import (
	"strconv"
	"strings"
	"time"

	"github.com/alicicek/llmpilot/internal/store"
)

// Record is History's track record (design v2): what the autopilot did this
// week, misses included — "11 switches · 0 walls · 1 held by you". It is
// counted from the event log, so it can only ever say what happened.
type Record struct {
	Switches int `json:"switches"`
	Walls    int `json:"walls"`
	Held     int `json:"held"`
	Failed   int `json:"failed"`
	// Line is the headline: "11 switches · 0 walls · 1 held by you".
	Line string `json:"line"`
	// Misses names each time llmpilot couldn't keep you going, newest
	// first: "Mon 03:10 · rin hit its limit".
	Misses []string `json:"misses"`
}

// recordWindow is the track record's span.
const recordWindow = 7 * 24 * time.Hour

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}

// computeRecord counts the last week's events. labels maps account ids to
// their names for the miss lines.
func computeRecord(evs []store.Event, labels map[string]string, now time.Time, loc *time.Location) Record {
	r := Record{Misses: []string{}}
	cutoff := now.Add(-recordWindow)
	for i := len(evs) - 1; i >= 0; i-- {
		e := evs[i]
		if e.At.Before(cutoff) {
			continue
		}
		switch e.Kind {
		case "autoswitch":
			r.Switches++
		case NoticeStopped:
			r.Walls++
			name := labels[e.AccountID]
			if name == "" {
				name = "An account"
			}
			r.Misses = append(r.Misses, e.At.In(loc).Format("Mon 15:04")+" · "+name+" hit its limit")
		case "held_by_you":
			r.Held++
		case "autoswitch_failed":
			r.Failed++
			msg := e.Message
			if i := strings.Index(msg, " · "); i > 0 {
				msg = msg[:i]
			}
			r.Misses = append(r.Misses, e.At.In(loc).Format("Mon 15:04")+" · "+msg)
		}
	}
	parts := []string{plural(r.Switches, "switch", "switches"), plural(r.Walls, "wall", "walls")}
	if r.Held > 0 {
		parts = append(parts, strconv.Itoa(r.Held)+" held by you")
	}
	if r.Failed > 0 {
		parts = append(parts, plural(r.Failed, "failed switch", "failed switches"))
	}
	r.Line = strings.Join(parts, " · ")
	return r
}
