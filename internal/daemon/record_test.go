package daemon

import (
	"testing"
	"time"

	"github.com/alicicek/llmpilot/internal/store"
)

func TestComputeRecordCountsTheWeekMissesIncluded(t *testing.T) {
	ev := func(ago time.Duration, kind, acct, msg string) store.Event {
		return store.Event{At: gNow.Add(-ago), Kind: kind, AccountID: acct, Message: msg}
	}
	evs := []store.Event{
		ev(9*24*time.Hour, "autoswitch", "b", "too old"),
		ev(6*24*time.Hour, "autoswitch", "b", ""),
		ev(3*24*time.Hour, NoticeStopped, "rin", "rin is at its limit · Back at 16:56"),
		ev(2*24*time.Hour, "held_by_you", "rin", ""),
		ev(26*time.Hour, "autoswitch_failed", "theo", "Couldn't switch to theo · It took too long. You're still on rin."),
		ev(time.Hour, "autoswitch", "c", ""),
		ev(time.Minute, "threshold", "rin", "noise"),
	}
	r := computeRecord(evs, map[string]string{"rin": "rin"}, gNow, time.UTC)
	if r.Switches != 2 || r.Walls != 1 || r.Held != 1 || r.Failed != 1 {
		t.Fatalf("record = %+v", r)
	}
	if r.Line != "2 switches · 1 wall · 1 held by you · 1 failed switch" {
		t.Errorf("line = %q", r.Line)
	}
	if len(r.Misses) != 2 || r.Misses[0] != "Sun 13:10 · Couldn't switch to theo" || r.Misses[1] != "Fri 15:10 · rin hit its limit" {
		t.Errorf("misses = %q", r.Misses)
	}
	if got := computeRecord(nil, nil, gNow, time.UTC).Line; got != "0 switches · 0 walls" {
		t.Errorf("empty = %q", got)
	}
}
