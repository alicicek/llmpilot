package pilotapi

import "time"

// Ready reports whether c is an account the autopilot could switch to right
// now: not the active one, switchable (not pinned), live (not stale), a
// fresh snapshot, and room under the threshold on every limit. This is the
// engine's live-candidate rule, exported so "Ready" on every surface means
// exactly what the engine will act on — never a UI threshold.
func (p Params) Ready(now time.Time, c Candidate, activeID string) bool {
	if c.Account.ID == activeID || c.Account.Pinned || c.Stale || !p.Fresh(now, c.Snapshot) {
		return false
	}
	u, _ := Utilization(c.Snapshot)
	return u < p.Threshold
}

// LeavePercent is where the autopilot leaves a bucket burning at burnPerMin
// (percent per minute): the adaptive rule's switch point — the projected
// wall nearer than the runway floor, never below the churn floor, never
// past the plan's ceiling. Fixed mode leaves at the threshold.
func (p Params) LeavePercent(burnPerMin float64, tierMultiplier int) float64 {
	if !p.Adaptive {
		return p.Threshold
	}
	ceiling := AdaptiveCeiling(tierMultiplier)
	if burnPerMin < 0.01 {
		return ceiling // no wall is coming; only the idle bound applies
	}
	if burnPerMin > MaxPlausibleBurn {
		burnPerMin = MaxPlausibleBurn
	}
	at := 100 - burnPerMin*p.RunwayFloor.Minutes()
	if at < AdaptiveUtilFloor {
		at = AdaptiveUtilFloor
	}
	if at > ceiling {
		at = ceiling
	}
	return at
}

// LeaveAt projects when the autopilot would switch away from the active
// candidate at its current pace — the moment its leave rule first says go,
// cooldown aside. Display math for the switch announcement; the engine's
// Decide stays the authority on what actually happens. ok is false when no
// switch is coming: no pace for the limit that would trigger it, or every
// limit resets before its switch point.
func (p Params) LeaveAt(active Candidate) (time.Time, bool) {
	snap := active.Snapshot
	if snap == nil {
		return time.Time{}, false
	}
	var best time.Time
	found := false
	for _, b := range snap.Buckets {
		burn, hasBurn := active.Burn[BucketKey(b.Kind, b.Scope)]
		at := p.Threshold
		if p.Adaptive && len(active.Burn) > 0 && hasBurn {
			at = p.LeavePercent(burn, active.TierMultiplier)
		}
		var when time.Time
		switch {
		case b.Percent >= at:
			when = snap.AsOf
		case hasBurn && burn >= 0.01:
			when = snap.AsOf.Add(time.Duration((at - b.Percent) / burn * float64(time.Minute)))
		default:
			continue // no pace for this limit: nothing to project
		}
		// A limit that resets within the runway floor of its switch point
		// heals itself first — the engine skips it the same way, but only
		// with pace data: cold (no burn anywhere) it leaves on the plain
		// threshold, reset or not.
		if b.ResetsAt != nil && p.Adaptive && len(active.Burn) > 0 && !when.Before(b.ResetsAt.Add(-p.RunwayFloor)) {
			continue
		}
		if b.ResetsAt != nil && !when.Before(*b.ResetsAt) {
			continue
		}
		if !found || when.Before(best) {
			best, found = when, true
		}
	}
	return best, found
}

// expiringWindow is how close two weekly resets must be to count as the
// same day: within it, the one with more room wins.
const expiringWindow = 12 * time.Hour

// weeklyReset is a candidate's all-models weekly reset, if it reports one.
func weeklyReset(c Candidate) (time.Time, bool) {
	if c.Snapshot == nil {
		return time.Time{}, false
	}
	for _, b := range c.Snapshot.Buckets {
		if (b.Kind == "weekly_all" || b.Kind == "seven_day") && b.ResetsAt != nil {
			return *b.ResetsAt, true
		}
	}
	return time.Time{}, false
}

// PickTarget is the account the autopilot switches to: among the ready
// ones (the engine's live-candidate rule), the one with the most room — or,
// with PreferExpiring, the one whose weekly limit resets soonest, so quota
// that is about to expire is used before quota that will keep. Resets
// within half a day of each other count as the same day, and room decides.
// Registry order breaks ties. nil when nothing is ready.
func (p Params) PickTarget(now time.Time, cands []Candidate, activeID string) *Candidate {
	var best *Candidate
	var bestU float64
	var bestReset time.Time
	var bestHasReset bool
	for i := range cands {
		c := &cands[i]
		if !p.Ready(now, *c, activeID) {
			continue
		}
		u, _ := Utilization(c.Snapshot)
		r, hasR := weeklyReset(*c)
		if best == nil {
			best, bestU, bestReset, bestHasReset = c, u, r, hasR
			continue
		}
		if p.PreferExpiring && hasR && (!bestHasReset || r.Before(bestReset.Add(-expiringWindow))) {
			best, bestU, bestReset, bestHasReset = c, u, r, hasR
			continue
		}
		if p.PreferExpiring && bestHasReset && (!hasR || bestReset.Before(r.Add(-expiringWindow))) {
			continue
		}
		if u < bestU {
			best, bestU, bestReset, bestHasReset = c, u, r, hasR
		}
	}
	return best
}
