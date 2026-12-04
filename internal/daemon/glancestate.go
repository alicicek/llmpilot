package daemon

import (
	"context"
	"time"

	"github.com/alicicek/llmpilot/internal/store"
	"github.com/alicicek/llmpilot/pilotapi"
)

// glanceLicenceTTL caches the autopilot entitlement for the glance: reading
// it is a Keychain lookup, and State runs on every request and push.
const glanceLicenceTTL = time.Minute

// stickyVal is one projected figure's two-poll hysteresis: a new value
// replaces the shown one only once a later poll agrees with it.
type stickyVal struct {
	shown, pending, pendingStamp time.Time
}

// stick holds a projected moment steady against poll-to-poll jitter, but
// never against news: an EARLIER moment (the wall coming sooner) shows at
// once, and a later one shows as soon as two polls in a row both say
// "later" — taking the newest. Requiring the exact same value twice froze a
// projection that drifted a step every poll (review P1). A shown moment
// that already passed gives way at once. stamp is the snapshot it came from.
func (d *Daemon) stick(key string, t, stamp time.Time) time.Time {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.sticky == nil {
		d.sticky = map[string]stickyVal{}
	}
	s := d.sticky[key]
	switch {
	case s.shown.IsZero() || s.shown.Before(stamp) || t.Before(s.shown):
		s = stickyVal{shown: t}
	case t.Equal(s.shown):
		s.pending, s.pendingStamp = time.Time{}, time.Time{}
	case !s.pending.IsZero() && !stamp.Equal(s.pendingStamp):
		// The previous poll already said later, and so does this one.
		s = stickyVal{shown: t}
	default:
		s.pending, s.pendingStamp = t, stamp
	}
	d.sticky[key] = s
	return s.shown
}

// policyParams is the live rule set: config.json read now, so a change in
// Settings applies on the next poll instead of the next daemon start. A
// corrupt file falls back to the defaults; the poll path logs it, the
// glance (on every request) stays quiet.
func (d *Daemon) policyParams() (pilotapi.Params, store.Config) {
	cfg, err := d.Store.Config()
	if err != nil {
		cfg = store.Config{}
	}
	return pilotapi.ParamsFrom(cfg.Autopilot), cfg
}

// autopilotEntitled is the cached "may the autopilot run" answer.
func (d *Daemon) autopilotEntitled(now time.Time) bool {
	if d.EntitlementAllowed == nil {
		return true
	}
	d.mu.Lock()
	if !d.glanceLicenceAt.IsZero() && now.Sub(d.glanceLicenceAt) < glanceLicenceTTL {
		ok := d.glanceLicenceOK
		d.mu.Unlock()
		return ok
	}
	d.mu.Unlock()
	ok := d.EntitlementAllowed("autopilot", now)
	d.mu.Lock()
	d.glanceLicenceAt, d.glanceLicenceOK = now.Round(0), ok
	d.mu.Unlock()
	return ok
}

// autopilotStatus: on | off | paused | free (the engine is here, Pro isn't)
// | unavailable (a build without the engine — nothing to offer).
func (d *Daemon) autopilotStatus(cfg store.Config, now time.Time) string {
	switch {
	case d.Pilot == nil && d.PolicyFor == nil, d.Switch == nil:
		return "unavailable"
	case !d.autopilotEntitled(now):
		return "free"
	case cfg.Autopilot.Disabled:
		return "off"
	case cfg.Autopilot.Paused(now):
		return "paused"
	}
	return "on"
}

// activeHold returns the hold on accountID, or nil once it lapsed or the
// user moved to another account — and moving away ENDS it, so coming back
// later doesn't revive a hold the user has forgotten (review P1).
func (d *Daemon) activeHold(accountID string, now time.Time) *Hold {
	d.mu.Lock()
	defer d.mu.Unlock()
	h := d.hold
	if h != nil && (!now.Before(h.Until) || (accountID != "" && h.AccountID != accountID)) {
		d.hold = nil
		return nil
	}
	if h == nil || h.AccountID != accountID {
		return nil
	}
	c := *h
	return &c
}

// recentSwitch returns the last autopilot switch while Switch Back is open.
func (d *Daemon) recentSwitch(now time.Time) *SwitchReceipt {
	d.mu.Lock()
	defer d.mu.Unlock()
	r := d.recent
	if r == nil || !now.Before(r.BackUntil) {
		return nil
	}
	c := *r
	return &c
}

// glanceFor assembles the glance inputs from daemon state and computes the
// answer plus each account's lane. accs/snaps are State's own reads.
func (d *Daemon) glanceFor(ctx context.Context, accs []AccountState, activeID string, now time.Time) (*Glance, map[string]Lane, store.GlanceDoc) {
	in := d.glanceInputsFor(ctx, accs, activeID, now)
	return d.glanceFrom(in, activeID, now)
}

// glanceInputsFor gathers the glance's inputs from daemon state.
func (d *Daemon) glanceInputsFor(ctx context.Context, accs []AccountState, activeID string, now time.Time) glanceInputs {
	params, cfg := d.policyParams()
	d.mu.Lock()
	quarantined := make(map[string]bool, len(d.quarantine))
	for id := range d.quarantine {
		quarantined[id] = true
	}
	lastSwitch := d.lastSwitch
	d.mu.Unlock()

	in := glanceInputs{
		now:        now,
		loc:        time.Local,
		params:     params,
		activeID:   activeID,
		autopilot:  d.autopilotStatus(cfg, now),
		lastSwitch: lastSwitch,
		hold:       d.activeHold(activeID, now),
		recent:     d.recentSwitch(now),
		stick:      d.stick,
	}
	if in.autopilot == "paused" {
		in.pausedUntil = cfg.Autopilot.PausedUntil
	}
	rh := d.currentRhythm()
	for _, as := range accs {
		ga := glanceAccount{acct: as.Account, snap: as.Snapshot, stale: as.Stale, quarantined: quarantined[as.ID], rhythm: rh}
		if as.ID == activeID && as.Snapshot != nil {
			burn := map[string]float64{}
			for _, b := range as.Snapshot.Buckets {
				if rate, ok := d.burnRate(as.ID, b.Kind, b.Scope, now); ok {
					burn[pilotapi.BucketKey(b.Kind, b.Scope)] = rate
				}
			}
			if len(burn) > 0 {
				ga.burn = burn
			}
			if d.TierMultiplier != nil {
				ga.tier = d.TierMultiplier(ctx, as.Account)
			}
			if d.PlanLabel != nil {
				in.plan = d.PlanLabel(ctx, as.Account)
			}
		}
		in.accounts = append(in.accounts, ga)
	}
	if activeID == "" && d.ActiveEmail != nil && d.ActiveEmail(ctx) != "" {
		in.unlisted = true
	}
	return in
}

// glanceFrom computes the answer, the lanes and the status line's copy.
func (d *Daemon) glanceFrom(in glanceInputs, activeID string, now time.Time) (*Glance, map[string]Lane, store.GlanceDoc) {
	g := computeGlance(in)
	lanes := make(map[string]Lane, len(in.accounts))
	doc := store.GlanceDoc{Version: store.GlanceVersion, WrittenAt: now.UTC(), ActiveID: activeID,
		Accounts: make(map[string]store.GlanceLineDoc, len(in.accounts))}
	if g != nil {
		doc.State = g.State
	}
	for i := range in.accounts {
		a := &in.accounts[i]
		lanes[a.acct.ID] = in.lane(a)
		ld := store.GlanceLineDoc{Line: in.figureLine(a, false), Private: in.figureLine(a, true)}
		if a.snap == nil {
			ld.Line, ld.Private = a.acct.Label+" …", in.privateLabel(a.acct.ID)+" …"
		} else {
			ld.AsOf = a.snap.AsOf
		}
		if g != nil && a.acct.ID == g.AccountID {
			ld.Line, ld.Private, ld.State = g.base, g.basePrivate, g.State
		}
		doc.Accounts[a.acct.ID] = ld
	}
	return g, lanes, doc
}

// writeGlance refreshes the status line's cache copy. It runs after every
// poll, not only on change: the figures' as-of moves each poll, and that
// alone decides whether the status line says "as of".
func (d *Daemon) writeGlance(doc store.GlanceDoc) {
	if doc.Accounts == nil {
		return
	}
	if err := d.Store.SaveGlance(doc); err != nil {
		d.Log.Warn("write status line glance", "err", err)
	}
}
