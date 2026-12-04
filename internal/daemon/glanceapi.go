package daemon

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/alicicek/llmpilot/internal/store"
	"github.com/alicicek/llmpilot/pilotapi"
)

// maxPause bounds a pause: it always has an end, and a week is the longest
// one that still means "for now".
const maxPause = 7 * 24 * time.Hour

// holdUntil is when a hold on an account lapses: when its open 5-hour
// window resets — the switch it skipped is over by then — and never more
// than 5 hours out. A weekly projection must not stretch "skip this one
// switch" into days (review P1).
func (d *Daemon) holdUntil(accountID string, now time.Time) time.Time {
	limit := now.Add(sessionLength)
	snap, err := d.Store.Snapshot(accountID)
	if err != nil || snap == nil {
		return limit
	}
	for _, b := range snap.Buckets {
		if isSession(b.Kind) && b.ResetsAt != nil && b.ResetsAt.After(now) && b.ResetsAt.Before(limit) {
			return *b.ResetsAt
		}
	}
	return limit
}

// handleHoldSet (POST /v1/autopilot/hold) vetoes the next switch away from
// the account Claude Code is on now. It skips exactly that switch: the hold
// lapses when the account's limit resets or the user moves themselves.
func (d *Daemon) handleHoldSet(w http.ResponseWriter, r *http.Request) {
	if !d.requireAuth(w, r) {
		return
	}
	if !requireJSON(w, r) {
		return
	}
	if d.Active == nil {
		httpError(w, http.StatusNotImplemented, errors.New("switching not wired"))
		return
	}
	activeID := d.Active(r.Context())
	acct, ok := d.accountByID(activeID)
	if activeID == "" || !ok {
		httpError(w, http.StatusConflict, sentence("Claude Code isn't on an account llmpilot watches, so there's no switch to hold"))
		return
	}
	now := time.Now()
	h := &Hold{AccountID: activeID, Until: d.holdUntil(activeID, now)}
	d.mu.Lock()
	d.hold = h
	d.mu.Unlock()
	d.appendEvent(store.Event{Kind: "held_by_you", AccountID: activeID,
		Message: "You held the switch · the autopilot stays off " + acct.Label + " until " + clock(h.Until, now, time.Local)})
	d.notify(r.Context())
	writeJSON(w, http.StatusOK, h)
}

// handleHoldClear (DELETE /v1/autopilot/hold) hands the switch back to the
// autopilot.
func (d *Daemon) handleHoldClear(w http.ResponseWriter, r *http.Request) {
	if !d.requireAuth(w, r) {
		return
	}
	d.mu.Lock()
	d.hold = nil
	d.mu.Unlock()
	d.notify(r.Context())
	writeJSON(w, http.StatusOK, map[string]bool{"held": false})
}

// handleSwitchBack (POST /v1/switch/back) undoes the autopilot's last
// switch while it's still fresh, then holds the account the user went back
// to — they chose it, so the autopilot must not move them straight off
// again.
func (d *Daemon) handleSwitchBack(w http.ResponseWriter, r *http.Request) {
	if !d.requireAuth(w, r) {
		return
	}
	if !requireJSON(w, r) {
		return
	}
	if d.Switch == nil || d.Active == nil {
		httpError(w, http.StatusNotImplemented, errors.New("switching not wired"))
		return
	}
	// {"to": id} names the account the caller means to go back to — a
	// notification's button carries it, so an older "Switched to theo"
	// can't undo a newer switch. Empty body: the latest switch.
	var req struct {
		To string `json:"to"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	now := time.Now()
	// Claim the receipt under the lock: two presses can't both switch.
	d.mu.Lock()
	rec := d.recent
	if rec != nil && now.Before(rec.BackUntil) && (req.To == "" || req.To == rec.From) {
		d.recent = nil
	} else {
		rec = nil
	}
	d.mu.Unlock()
	restore := func() {
		d.mu.Lock()
		if d.recent == nil {
			d.recent = rec
		}
		d.mu.Unlock()
	}
	if rec == nil {
		httpError(w, http.StatusConflict, sentence("Switch Back is open for 10 minutes after the autopilot switches you. Switch from the account list instead."))
		return
	}
	if d.Active(r.Context()) != rec.To {
		restore()
		httpError(w, http.StatusConflict, sentence("You've already moved since that switch. Switch from the account list instead."))
		return
	}
	from, ok := d.accountByID(rec.From)
	if !ok {
		httpError(w, http.StatusConflict, sentence("That account is no longer in llmpilot."))
		return
	}
	// The same guard as /v1/switch, before any refresh is spent: a watched
	// account can't be switched to (review P2).
	if d.Pinned != nil && d.Pinned(from) {
		httpError(w, http.StatusConflict, sentence(from.Label+" is watched, so llmpilot can't switch to it."))
		return
	}
	if err := d.Switch(r.Context(), rec.From); err != nil {
		restore()
		httpError(w, http.StatusConflict, err)
		return
	}
	until := d.holdUntil(rec.From, now)
	d.mu.Lock()
	d.hold = &Hold{AccountID: rec.From, Until: until}
	d.lastSwitch = now
	d.mu.Unlock()
	d.appendEvent(store.Event{Kind: "switched_back", AccountID: rec.From,
		Message: "Switched back to " + from.Label + " · the autopilot stays off it until " + clock(until, now, time.Local)})
	d.noteNewStashEntries(r.Context())
	d.notify(r.Context())
	writeJSON(w, http.StatusOK, map[string]string{"switched_to": rec.From})
}

// handlePauseSet (POST /v1/autopilot/pause) pauses the autopilot until a
// moment: {"until": RFC 3339} or {"minutes": n}. A pause always has an end.
func (d *Daemon) handlePauseSet(w http.ResponseWriter, r *http.Request) {
	if !d.requireAuth(w, r) {
		return
	}
	if !requireJSON(w, r) {
		return
	}
	var req struct {
		Until   *time.Time `json:"until"`
		Minutes int        `json:"minutes"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpError(w, http.StatusBadRequest, errors.New(`body must be {"until": "<RFC 3339>"} or {"minutes": n}`))
		return
	}
	now := time.Now()
	var until time.Time
	switch {
	case req.Until != nil:
		until = *req.Until
	case req.Minutes > 0:
		until = now.Add(time.Duration(req.Minutes) * time.Minute)
	default:
		httpError(w, http.StatusBadRequest, errors.New("a pause needs an end: until or minutes"))
		return
	}
	if !until.After(now) || until.Sub(now) > maxPause {
		httpError(w, http.StatusBadRequest, errors.New("a pause must end within the next 7 days"))
		return
	}
	until = until.UTC().Truncate(time.Second)
	if err := d.updateAutopilot(func(c *pilotapi.AutopilotConfig) { c.PausedUntil = &until }); err != nil {
		httpError(w, http.StatusInternalServerError, err)
		return
	}
	d.appendEvent(store.Event{Kind: "autopilot_paused", Message: "Autopilot paused until " + clock(until, now, time.Local)})
	d.notify(r.Context())
	writeJSON(w, http.StatusOK, map[string]time.Time{"paused_until": until})
}

// handlePauseClear (DELETE /v1/autopilot/pause) resumes the autopilot.
func (d *Daemon) handlePauseClear(w http.ResponseWriter, r *http.Request) {
	if !d.requireAuth(w, r) {
		return
	}
	if err := d.updateAutopilot(func(c *pilotapi.AutopilotConfig) { c.PausedUntil = nil }); err != nil {
		httpError(w, http.StatusInternalServerError, err)
		return
	}
	d.notify(r.Context())
	writeJSON(w, http.StatusOK, map[string]bool{"paused": false})
}

// updateAutopilot read-modify-writes config.json's autopilot section. A
// corrupt file is refused, never overwritten with defaults.
func (d *Daemon) updateAutopilot(fn func(*pilotapi.AutopilotConfig)) error {
	cfg, err := d.Store.Config()
	if err != nil {
		return err
	}
	fn(&cfg.Autopilot)
	return d.Store.SaveConfig(cfg)
}

// sentence is an error worded for a person: the apps show it as written,
// capitals and full stop included.
type sentence string

func (s sentence) Error() string { return string(s) }

// appendEvent logs one event; a failed write is logged, never fatal.
func (d *Daemon) appendEvent(ev store.Event) {
	if err := d.Store.AppendEvent(ev); err != nil {
		d.Log.Error("append event", "kind", ev.Kind, "err", err)
	}
}
