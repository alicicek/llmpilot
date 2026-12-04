package pilotapi

import (
	"testing"
	"time"
)

func leaveCand(asOf time.Time, pct float64, resetIn time.Duration, burn float64, hasBurn bool) Candidate {
	reset := asOf.Add(resetIn)
	c := Candidate{
		Account:  Account{ID: "rin"},
		Snapshot: &UsageSnapshot{AsOf: asOf, Buckets: []Bucket{{Kind: "session", Percent: pct, ResetsAt: &reset}}},
	}
	if hasBurn {
		c.Burn = map[string]float64{BucketKey("session", ""): burn}
	}
	return c
}

func TestLeaveAt(t *testing.T) {
	now := time.Date(2026, 11, 2, 15, 0, 0, 0, time.UTC)
	adaptive := ParamsFrom(AutopilotConfig{})
	fixed := ParamsFrom(AutopilotConfig{ThresholdPercent: 90})
	for _, tc := range []struct {
		name   string
		p      Params
		c      Candidate
		want   time.Duration
		wantOK bool
	}{
		{"adaptive rides to the ceiling", adaptive, leaveCand(now, 80, 3*time.Hour, 0.5, true), 24 * time.Minute, true},
		{"adaptive fast burn leaves now", adaptive, leaveCand(now, 80, 3*time.Hour, 3, true), 0, true},
		{"fixed leaves at the threshold", fixed, leaveCand(now, 80, 3*time.Hour, 0.5, true), 20 * time.Minute, true},
		{"resets before the switch point", adaptive, leaveCand(now, 80, 20*time.Minute, 0.5, true), 0, false},
		{"no pace, under threshold", adaptive, leaveCand(now, 80, 3*time.Hour, 0, false), 0, false},
		{"no pace, over threshold", adaptive, leaveCand(now, 91, 3*time.Hour, 0, false), 0, true},
		{"idle at the ceiling", adaptive, leaveCand(now, 93, 3*time.Hour, 0, true), 0, true},
		{"idle under the ceiling", adaptive, leaveCand(now, 85, 3*time.Hour, 0, true), 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			at, ok := tc.p.LeaveAt(tc.c)
			if ok != tc.wantOK {
				t.Fatalf("ok = %v, want %v (at %v)", ok, tc.wantOK, at)
			}
			if ok && at.Sub(now) != tc.want {
				t.Errorf("leave in %v, want %v", at.Sub(now), tc.want)
			}
		})
	}
}

func TestLeavePercentBounds(t *testing.T) {
	p := ParamsFrom(AutopilotConfig{})
	if got := p.LeavePercent(5, 0); got != AdaptiveUtilFloor {
		t.Errorf("fast burn: %v, want the churn floor %v", got, AdaptiveUtilFloor)
	}
	if got := p.LeavePercent(0.1, 20); got != 97 {
		t.Errorf("slow burn on Max 20×: %v, want the 97 ceiling", got)
	}
	if got := p.LeavePercent(1, 0); got != 92 {
		t.Errorf("1%%/min: %v, want 92", got)
	}
}

func TestReadyIsTheCandidateRule(t *testing.T) {
	now := time.Date(2026, 11, 2, 15, 0, 0, 0, time.UTC)
	p := ParamsFrom(AutopilotConfig{})
	c := leaveCand(now, 7, 3*time.Hour, 0, false)
	c.Account.ID = "theo"
	if !p.Ready(now, c, "rin") {
		t.Fatal("a live, fresh account with room must be ready")
	}
	for name, mod := range map[string]func(*Candidate){
		"active":  func(c *Candidate) { c.Account.ID = "rin" },
		"pinned":  func(c *Candidate) { c.Account.Pinned = true },
		"stale":   func(c *Candidate) { c.Stale = true },
		"old":     func(c *Candidate) { c.Snapshot.AsOf = now.Add(-time.Hour) },
		"no room": func(c *Candidate) { c.Snapshot.Buckets[0].Percent = 90 },
	} {
		cc := leaveCand(now, 7, 3*time.Hour, 0, false)
		cc.Account.ID = "theo"
		mod(&cc)
		if p.Ready(now, cc, "rin") {
			t.Errorf("%s: must not be ready", name)
		}
	}
}

func TestPickTargetPrefersExpiringQuota(t *testing.T) {
	now := time.Date(2026, 11, 2, 15, 0, 0, 0, time.UTC)
	mk := func(id string, used float64, weeklyIn time.Duration) Candidate {
		r := now.Add(weeklyIn)
		return Candidate{Account: Account{ID: id}, Snapshot: &UsageSnapshot{AsOf: now, Buckets: []Bucket{
			{Kind: "session", Percent: used}, {Kind: "weekly_all", Percent: used, ResetsAt: &r},
		}}}
	}
	cands := []Candidate{
		mk("rin", 95, 3*24*time.Hour), // active
		mk("theo", 7, 5*24*time.Hour), // most room, keeps for days
		mk("kai", 40, 20*time.Hour),   // expires tomorrow
		mk("ivy", 30, 26*time.Hour),   // expires a few hours later: same day, more room
	}
	on := ParamsFrom(AutopilotConfig{})
	if got := on.PickTarget(now, cands, "rin"); got == nil || got.Account.ID != "ivy" {
		t.Fatalf("prefer expiring: got %+v, want ivy (expires soonest, within the day the one with more room)", got)
	}
	off := false
	plain := ParamsFrom(AutopilotConfig{PreferExpiring: &off})
	if got := plain.PickTarget(now, cands, "rin"); got == nil || got.Account.ID != "theo" {
		t.Fatalf("off: got %+v, want theo (most room)", got)
	}
	if got := on.PickTarget(now, cands[:1], "rin"); got != nil {
		t.Fatalf("nothing ready: got %+v", got)
	}
}
