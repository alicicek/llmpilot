package daemon

import (
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/alicicek/llmpilot/internal/store"
	"github.com/alicicek/llmpilot/pilotapi"
)

// The five glance states (design v2). Every glance surface — menu bar icon,
// popover headline, status line, cockpit headline — shows exactly one, and
// all of them read it from here, so they can never disagree.
const (
	GlanceCovered     = "covered"      // nothing will stop you, or the autopilot has it
	GlanceHandoff     = "handoff"      // a switch is planned within announceLead
	GlanceNeedsYou    = "needs_you"    // a wall is coming and nothing will move you
	GlanceStopped     = "stopped"      // you're at a limit
	GlanceNotWatching = "not_watching" // no live data to stand on
)

const (
	// announceLead is how far ahead a planned switch is announced.
	announceLead = 30 * time.Minute
	// needsYouLead is how near a wall must be, with nothing to move you,
	// before it needs you.
	needsYouLead = 60 * time.Minute
	// runwayHorizon bounds the fleet simulation: past it, a pace measured
	// over the last quarter hour says nothing honest.
	runwayHorizon = 12 * time.Hour
	// staleStampAfter is when a live figure starts carrying "as of".
	staleStampAfter = 5 * time.Minute
	// switchBackFor is how long Switch Back stays on offer after a switch.
	switchBackFor = 10 * time.Minute
	// sessionLength is the 5-hour window.
	sessionLength = 5 * time.Hour
)

// Glance is the one answer, served as State.Glance.
type Glance struct {
	State string `json:"state"`
	// Reason refines not_watching: reading | stale | unlisted | unknown |
	// signed_out. Empty otherwise.
	Reason    string `json:"reason,omitempty"`
	AccountID string `json:"account_id,omitempty"`
	Label     string `json:"label,omitempty"`
	Plan      string `json:"plan,omitempty"`
	Headline  string `json:"headline"`
	Detail    string `json:"detail,omitempty"`
	// Next is the one thing that happens next, with its one action. Absent
	// when nothing is coming.
	Next *GlanceNext `json:"next,omitempty"`
	// Line is the status line phrase; LinePrivate the same with account
	// labels replaced by "acct N".
	Line        string     `json:"line"`
	LinePrivate string     `json:"line_private"`
	Spoken      string     `json:"spoken"`
	Icon        GlanceIcon `json:"icon"`
	// Binding is the active account's limit that stops it first.
	Binding *GlanceLimit `json:"binding,omitempty"`
	// WallLimit is the limit the wall (or the stop) belongs to — always one
	// that stops Claude, never a per-model limit. Notices name it.
	WallLimit *GlanceLimit `json:"wall_limit,omitempty"`
	// Autopilot: on | off | paused | free (unlicensed) | unavailable (no
	// engine in this build).
	Autopilot    string     `json:"autopilot"`
	PausedUntil  *time.Time `json:"paused_until,omitempty"`
	CoveredUntil *time.Time `json:"covered_until,omitempty"`
	WallAt       *time.Time `json:"wall_at,omitempty"`
	BackAt       *time.Time `json:"back_at,omitempty"`
	// Switch is the switch the autopilot will make; Would is the one it
	// would make if it were on (free / off), for the one-time offer.
	Switch *PlannedSwitch `json:"switch,omitempty"`
	Would  *PlannedSwitch `json:"would,omitempty"`
	// Ready is the account the autopilot would pick right now, if any.
	Ready string `json:"ready,omitempty"`
	// ReadyAt is when the first account becomes ready, when none is now.
	ReadyAt   *time.Time     `json:"ready_at,omitempty"`
	ReadyNext string         `json:"ready_next,omitempty"`
	Hold      *Hold          `json:"hold,omitempty"`
	Recent    *SwitchReceipt `json:"recent,omitempty"`
	// Fresh: no 5-hour window is open — the meter has nothing of this
	// window to show.
	Fresh bool `json:"fresh,omitempty"`
	// Gauge is the popover's picture: how much is left, the headline's
	// tone, and a line from now to the reset. Absent while not watching.
	Gauge *GlanceGauge `json:"gauge,omitempty"`
	// AsOf is when the figures were read (the active account's snapshot).
	AsOf time.Time `json:"as_of"`

	// base is Line before any "as of" stamp — the status line's cache copy
	// stamps staleness itself, at render time.
	base, basePrivate string
}

// GlanceNext is the Next line. Action is a machine verb the surfaces map to
// a control: hold | switch | switch_back | resume | add_account.
type GlanceNext struct {
	Text   string `json:"text"`
	Action string `json:"action,omitempty"`
	Label  string `json:"label,omitempty"`
	Target string `json:"target,omitempty"`
}

// GlanceGauge is the popover's picture (design v3, owner pick "B",
// 2026-11-03): a usage bar for the limit that matters, the headline's
// tone, and when that limit resets. Left is the share still unused
// (0–100); Of says which limit in words ("left this week"); Tone colours
// the headline: ok (it lasts) | warn (it runs out early, or you're out) |
// info (a switch is booked) | "" (no verdict yet); Resets is "Resets Wed
// 19:00 · in 1 day 5 h".
type GlanceGauge struct {
	Left   float64 `json:"left"`
	Of     string  `json:"of"`
	Tone   string  `json:"tone,omitempty"`
	Resets string  `json:"resets,omitempty"`
	// Stamp is the figures' age once they're a few minutes old ("as of
	// 8 min ago"), on its own for a surface that draws no reset line.
	Stamp string `json:"stamp,omitempty"`
	// Kind and Scope name the limit this gauge is about, so a surface
	// that lists every limit can mark the one the verdict speaks of.
	Kind  string `json:"kind,omitempty"`
	Scope string `json:"scope,omitempty"`
}

// GlanceIcon drives the menu bar template image. Glyph: ring | handoff |
// text | paused | drained. Remaining is the binding limit's share left
// (0–1); Text is the figure for the text glyph ("40m", "16:56").
type GlanceIcon struct {
	Glyph     string  `json:"glyph"`
	Remaining float64 `json:"remaining"`
	Text      string  `json:"text,omitempty"`
}

// GlanceLimit is one limit as the glance speaks of it. Projected is where
// it lands at its reset at this pace (the bullet meter's tick).
type GlanceLimit struct {
	Kind      string     `json:"kind"`
	Scope     string     `json:"scope,omitempty"`
	Name      string     `json:"name"`
	Percent   float64    `json:"percent"`
	ResetsAt  *time.Time `json:"resets_at,omitempty"`
	Projected *float64   `json:"projected,omitempty"`
	WallAt    *time.Time `json:"wall_at,omitempty"`
}

// PlannedSwitch is a switch the autopilot has coming.
type PlannedSwitch struct {
	From string    `json:"from"`
	To   string    `json:"to"`
	At   time.Time `json:"at"`
}

// Hold is a user's veto of the next switch away from one account.
type Hold struct {
	AccountID string    `json:"account_id"`
	Until     time.Time `json:"until"`
}

// SwitchReceipt is the last autopilot switch, kept for Switch Back.
type SwitchReceipt struct {
	From      string    `json:"from"`
	To        string    `json:"to"`
	At        time.Time `json:"at"`
	Why       string    `json:"why"`
	BackUntil time.Time `json:"back_until"`
}

// Lane is one account's status word on every surface (copy deck status
// ladder): now | ready | fresh | resting | low | open | stale | signed_out.
type Lane struct {
	Status  string       `json:"status"`
	Word    string       `json:"word"`
	Figure  string       `json:"figure,omitempty"`
	Ready   bool         `json:"ready"`
	Watched bool         `json:"watched,omitempty"`
	Binding *GlanceLimit `json:"binding,omitempty"`
	Until   *time.Time   `json:"until,omitempty"`
	// Limits is every limit Anthropic lists for the account, one row each,
	// in Anthropic's order: 5-hour, weekly, then each model's.
	Limits []LaneLimit `json:"limits,omitempty"`
}

// LaneLimit is one limit as a row draws it. Used is the share used (0–100)
// and Figure the same in words ("72%"); Resets says when it comes back
// ("resets Tue 12:00") or that a 5-hour window isn't open ("not started").
// A limit that has reset since the account was last read has no figure to
// give: its Figure is the word "reset" and Resets says since when ("since
// Wed 19:00").
type LaneLimit struct {
	Kind   string  `json:"kind"`
	Scope  string  `json:"scope,omitempty"`
	Name   string  `json:"name"`
	Used   float64 `json:"used"`
	Figure string  `json:"figure"`
	Resets string  `json:"resets,omitempty"`
}

// glanceAccount is one account's inputs.
type glanceAccount struct {
	acct        store.Account
	snap        *store.UsageSnapshot
	stale       bool
	quarantined bool
	burn        map[string]float64 // only the active account's matters
	tier        int
	// rhythm is the person's working hours, shared by every account: a
	// weekly limit's forecast spreads its pace over them (rhythm.go).
	rhythm *rhythm
}

// glanceInputs is everything computeGlance reads — pure data, so every rule
// is table-testable.
type glanceInputs struct {
	now      time.Time
	loc      *time.Location
	params   pilotapi.Params
	accounts []glanceAccount // registry order (the user's order)
	activeID string
	// unlisted is set when Claude Code is signed in to an account the
	// registry doesn't know.
	unlisted    bool
	autopilot   string // on | off | paused | unavailable
	pausedUntil *time.Time
	lastSwitch  time.Time
	hold        *Hold
	recent      *SwitchReceipt
	plan        string
	// stick applies the two-poll hysteresis to a projected, rounded moment.
	// nil = identity (tests).
	stick func(key string, t time.Time, stamp time.Time) time.Time
}

func (in *glanceInputs) stuck(key string, t, stamp time.Time) time.Time {
	if in.stick == nil {
		return t
	}
	return in.stick(key, t, stamp)
}

func (in *glanceInputs) find(id string) *glanceAccount {
	for i := range in.accounts {
		if in.accounts[i].acct.ID == id {
			return &in.accounts[i]
		}
	}
	return nil
}

func (in *glanceInputs) label(id string) string {
	if a := in.find(id); a != nil {
		return a.acct.Label
	}
	return id
}

// privateLabel is the privacy-mode name: "acct N" by registry position.
func (in *glanceInputs) privateLabel(id string) string {
	for i := range in.accounts {
		if in.accounts[i].acct.ID == id {
			return "acct " + strconv.Itoa(i+1)
		}
	}
	return "acct"
}

func (a *glanceAccount) candidate() pilotapi.Candidate {
	return pilotapi.Candidate{Account: a.acct, Snapshot: a.snap, Stale: a.stale || a.quarantined, Burn: a.burn, TierMultiplier: a.tier}
}

// isSession reports a 5-hour window kind.
func isSession(kind string) bool { return kind == "session" || kind == "five_hour" }

// isWeekly reports the all-models weekly kind.
func isWeekly(kind string) bool { return kind == "weekly_all" || kind == "seven_day" }

// stopsClaude reports whether 100% of this limit stops Claude entirely. A
// per-model limit only stops that model — other models keep working.
func stopsClaude(b store.Bucket) bool { return b.Scope == "" }

// openBuckets drops limits whose reset already passed: the snapshot's
// percentage for them is history, not the present.
func openBuckets(snap *store.UsageSnapshot, now time.Time) []store.Bucket {
	if snap == nil {
		return nil
	}
	out := make([]store.Bucket, 0, len(snap.Buckets))
	for _, b := range snap.Buckets {
		if b.ResetsAt != nil && !b.ResetsAt.After(now) {
			continue
		}
		out = append(out, b)
	}
	return out
}

// weeklyPace is the week's average pace (percent per minute) for a weekly
// limit, once enough of the week has passed to mean anything.
func weeklyPace(b store.Bucket, asOf time.Time) (float64, bool) {
	if !isWeekly(b.Kind) || b.ResetsAt == nil || b.Percent <= 0 {
		return 0, false
	}
	elapsed := asOf.Sub(b.ResetsAt.Add(-weekLength))
	if elapsed < weeklyMinElapsed {
		return 0, false
	}
	return b.Percent / elapsed.Minutes(), true
}

// pace is a limit's best known pace. A weekly limit runs on the week's
// average — the last quarter hour (idle or busy) says nothing about a
// 7-day window, and the account's forecast uses the same average, so every
// surface agrees. Every other limit runs on the live burn.
func pace(a *glanceAccount, b store.Bucket) (float64, bool) {
	if isWeekly(b.Kind) {
		if a.snap == nil {
			return 0, false
		}
		return weeklyPace(b, a.snap.AsOf)
	}
	r, ok := a.burn[pilotapi.BucketKey(b.Kind, b.Scope)]
	return r, ok
}

// limitOf builds the glance view of one bucket, with its projection when
// the pace is known.
func limitOf(a *glanceAccount, b store.Bucket) *GlanceLimit {
	l := &GlanceLimit{Kind: b.Kind, Scope: b.Scope, Name: limitName(b.Kind, b.Scope), Percent: b.Percent, ResetsAt: b.ResetsAt}
	r, ok := pace(a, b)
	if !ok || a.snap == nil {
		return l
	}
	if isWeekly(b.Kind) && b.ResetsAt != nil {
		// The week's pace over the hours this person works, the live pace
		// leading while it runs hotter than their usual hour.
		land, wall := weeklyRun(b, a.snap.AsOf, r, a.burn[pilotapi.BucketKey(b.Kind, b.Scope)], a.rhythm)
		l.Projected, l.WallAt = &land, wall
		return l
	}
	if b.ResetsAt != nil {
		land := b.Percent + r*b.ResetsAt.Sub(a.snap.AsOf).Minutes()
		if land > 100 {
			land = 100
		}
		l.Projected = &land
	}
	if ttw, coming := pilotapi.TimeToWall(b.Percent, r); coming {
		wall := a.snap.AsOf.Add(ttw)
		if b.ResetsAt == nil || wall.Before(*b.ResetsAt) {
			l.WallAt = &wall
		}
	}
	return l
}

// binding picks the limit that stops an account first: the earliest
// projected wall before its reset; without one, a limit already near its
// wall (≥ 80%, fullest first); otherwise the 5-hour window — the limit a
// working day runs into.
func binding(a *glanceAccount, now time.Time) *GlanceLimit {
	buckets := openBuckets(a.snap, now)
	if len(buckets) == 0 {
		return nil
	}
	var best *GlanceLimit
	for _, b := range buckets {
		l := limitOf(a, b)
		if l.WallAt != nil && (best == nil || best.WallAt == nil || l.WallAt.Before(*best.WallAt)) {
			best = l
		}
	}
	if best != nil {
		return best
	}
	for _, b := range buckets {
		if b.Percent >= 80 && (best == nil || b.Percent > best.Percent) {
			best = limitOf(a, b)
		}
	}
	if best != nil {
		return best
	}
	for _, b := range buckets {
		if isSession(b.Kind) {
			return limitOf(a, b)
		}
	}
	top := buckets[0]
	for _, b := range buckets[1:] {
		if b.Percent > top.Percent {
			top = b
		}
	}
	return limitOf(a, top)
}

// fresh reports an account with no 5-hour window open: its next message
// starts a full 5 hours.
func fresh(a *glanceAccount, now time.Time) bool {
	if a.snap == nil || pilotapi.NoFiveHourLimit(a.snap) {
		return false
	}
	for _, b := range a.snap.Buckets {
		if !isSession(b.Kind) {
			continue
		}
		if b.ResetsAt != nil && b.ResetsAt.After(now) {
			return false
		}
		if b.ResetsAt == nil && b.Percent > 0 {
			return false
		}
	}
	return true
}

// atWall reports the limit an account is stopped on (100% of a limit that
// stops Claude), or nil.
func atWall(a *glanceAccount, now time.Time) *store.Bucket {
	var hit *store.Bucket
	for _, b := range openBuckets(a.snap, now) {
		if b.Percent >= 100 && stopsClaude(b) {
			bb := b
			// The latest reset is when it's truly back.
			if hit == nil || (bb.ResetsAt != nil && (hit.ResetsAt == nil || bb.ResetsAt.After(*hit.ResetsAt))) {
				hit = &bb
			}
		}
	}
	return hit
}

// readyAt is when a not-ready, switchable account becomes ready: the latest
// reset among the limits keeping it at or over the threshold.
func readyAt(a *glanceAccount, p pilotapi.Params, now time.Time) (time.Time, bool) {
	var until time.Time
	for _, b := range openBuckets(a.snap, now) {
		if b.Percent < p.Threshold {
			continue
		}
		if b.ResetsAt == nil {
			return time.Time{}, false
		}
		if b.ResetsAt.After(until) {
			until = *b.ResetsAt
		}
	}
	return until, !until.IsZero()
}

// lane computes one account's status word (copy deck status ladder).
func (in *glanceInputs) lane(a *glanceAccount) Lane {
	now := in.now
	l := Lane{Watched: a.acct.Pinned}
	l.Ready = in.activeID != "" && in.params.Ready(now, a.candidate(), in.activeID)
	l.Binding = binding(a, now)
	if !a.quarantined {
		// A rejected sign-in's last numbers are not this account's limits
		// any more: it lists none until it is signed in again.
		l.Limits = in.limitRows(a)
	}
	figure := ""
	if l.Binding != nil {
		figure = pct(l.Binding.Percent)
		if !isSession(l.Binding.Kind) {
			figure = limitShortWord(l.Binding) + " " + figure
		}
	}
	switch {
	case a.quarantined:
		l.Status, l.Word = "signed_out", "Sign-in expired"
	case a.snap == nil:
		l.Status, l.Word = "stale", "Reading limits…"
	case a.stale || now.Sub(a.snap.AsOf) > in.params.MaxSnapshotAge:
		l.Status, l.Word, l.Figure = "stale", "as of "+ago(a.snap.AsOf, now), figure
	case a.acct.ID == in.activeID:
		l.Status, l.Word, l.Figure = "now", "Now", figure
	default:
		if until, ok := readyAt(a, in.params, now); ok && !l.Ready {
			u := until
			// The figure is the limit keeping it resting, not the binding
			// one: "Resting until 16:30 · 98%".
			for _, b := range openBuckets(a.snap, now) {
				if b.Percent >= in.params.Threshold && b.ResetsAt != nil && b.ResetsAt.Equal(until) {
					l.Binding = limitOf(a, b) // the meter shows what it's resting on
					figure = pct(b.Percent)
					if !isSession(b.Kind) {
						figure = limitShortWord(l.Binding) + " " + figure
					}
				}
			}
			l.Status, l.Word, l.Figure, l.Until = "resting", "Resting until "+clock(until, now, in.loc), figure, &u
			break
		}
		switch {
		case fresh(a, now):
			l.Status, l.Word = "fresh", "Fresh"
		case l.Ready:
			l.Status, l.Word, l.Figure = "ready", "Ready", figure
			if l.Binding != nil && isSession(l.Binding.Kind) {
				l.Figure = figure + " used"
			}
		case l.Binding != nil && l.Binding.Percent >= 70:
			l.Status, l.Word, l.Figure = "low", "Low", figure
		default:
			l.Status, l.Word, l.Figure = "open", "", figure
		}
	}
	if a.acct.Pinned && l.Status != "now" && l.Status != "signed_out" {
		if l.Word == "" || l.Status == "fresh" || l.Status == "open" || l.Status == "low" || l.Status == "ready" {
			l.Word = "Watched"
		} else {
			l.Word = "Watched · " + l.Word
		}
	}
	return l
}

// limitRows lists every limit the account's last read holds, in Anthropic's
// own order. A limit whose reset has passed since that read has no figure:
// the old percentage is history, and what has been used since is unread —
// so the row says "reset" and since when, and claims no number.
func (in *glanceInputs) limitRows(a *glanceAccount) []LaneLimit {
	if a.snap == nil {
		return nil
	}
	rows := make([]LaneLimit, 0, len(a.snap.Buckets))
	for _, b := range a.snap.Buckets {
		used := math.Max(0, math.Min(100, b.Percent))
		row := LaneLimit{Kind: b.Kind, Scope: b.Scope, Name: limitRowName(b.Kind, b.Scope), Used: used, Figure: pct(used)}
		// Anthropic stamps a model's reset a second before the week's
		// (18:59:59 beside 19:00:00): to the minute, they are one moment.
		var at time.Time
		if b.ResetsAt != nil {
			at = b.ResetsAt.Round(time.Minute)
		}
		switch {
		case b.ResetsAt != nil && !b.ResetsAt.After(in.now):
			row.Used, row.Figure = 0, "reset"
			row.Resets = "since " + pastDayClock(at, in.now, in.loc)
		case b.ResetsAt != nil:
			row.Resets = "resets " + dayClock(at, in.now, in.loc)
		case isSession(b.Kind) && b.Percent <= 0:
			row.Resets = "not started"
		}
		rows = append(rows, row)
	}
	sort.SliceStable(rows, func(i, j int) bool { return limitRank(rows[i].Kind) < limitRank(rows[j].Kind) })
	return rows
}

// limitRank orders limit rows the way Anthropic's usage page does.
func limitRank(kind string) int {
	switch {
	case isSession(kind):
		return 0
	case isWeekly(kind):
		return 1
	}
	return 2
}

// limitRowName is a limit's short row label: "5-hour", "Weekly", a model's
// own name ("Fable"). Unknown kinds keep their wire name, spaced out.
func limitRowName(kind, scope string) string {
	switch {
	case isSession(kind):
		return "5-hour"
	case isWeekly(kind):
		return "Weekly"
	case scope != "":
		return scope
	}
	return strings.ReplaceAll(kind, "_", " ")
}

// pastDayClock is a moment already behind us, with its day: "today 12:00",
// "Wed 19:00" within the last week, a date ("2 Dec") further back.
func pastDayClock(t, now time.Time, loc *time.Location) string {
	lt, ln := t.In(loc), now.In(loc)
	switch {
	case lt.Year() == ln.Year() && lt.YearDay() == ln.YearDay():
		return "today " + lt.Format("15:04")
	case now.Sub(t) < 6*24*time.Hour:
		return lt.Format("Mon 15:04")
	default:
		return lt.Format("2 Jan")
	}
}

func limitShortWord(l *GlanceLimit) string {
	switch {
	case isWeekly(l.Kind):
		return "weekly"
	case l.Scope != "":
		return l.Scope
	}
	return strings.ReplaceAll(l.Kind, "_", " ")
}

// bestReady is the account the engine would pick: pilotapi's PickTarget,
// the very rule the engine decides with.
func (in *glanceInputs) bestReady() *glanceAccount {
	cands := make([]pilotapi.Candidate, len(in.accounts))
	for i := range in.accounts {
		cands[i] = in.accounts[i].candidate()
	}
	c := in.params.PickTarget(in.now, cands, in.activeID)
	if c == nil {
		return nil
	}
	return in.find(c.Account.ID)
}

// firstReady is the switchable account that becomes ready soonest, when
// none is ready now.
func (in *glanceInputs) firstReady() (*glanceAccount, time.Time) {
	var best *glanceAccount
	var at time.Time
	for i := range in.accounts {
		a := &in.accounts[i]
		if a.acct.ID == in.activeID || a.acct.Pinned || a.stale || a.quarantined || a.snap == nil {
			continue
		}
		t, ok := readyAt(a, in.params, in.now)
		if !ok {
			continue
		}
		if best == nil || t.Before(at) {
			best, at = a, t
		}
	}
	return best, at
}

// moving reports whether the autopilot will act for the user right now.
func (in *glanceInputs) moving() bool {
	if in.autopilot != "on" {
		return false
	}
	return in.hold == nil || in.hold.AccountID != in.activeID || !in.now.Before(in.hold.Until)
}

// computeGlance is the five-state model. It returns nil for an empty fleet
// (every surface shows its own "add your first account" state).
func computeGlance(in glanceInputs) *Glance {
	if len(in.accounts) == 0 {
		return nil
	}
	if in.loc == nil {
		in.loc = time.Local
	}
	now := in.now
	g := &Glance{Autopilot: in.autopilot, PausedUntil: in.pausedUntil, Plan: in.plan, AsOf: now}
	if in.hold != nil && now.Before(in.hold.Until) && in.hold.AccountID == in.activeID {
		h := *in.hold
		g.Hold = &h
	}
	if in.recent != nil && now.Before(in.recent.BackUntil) && in.recent.To == in.activeID {
		r := *in.recent
		g.Recent = &r
	}

	active := in.find(in.activeID)
	if active == nil {
		g.State = GlanceNotWatching
		g.Icon = GlanceIcon{Glyph: "drained"}
		if in.unlisted {
			g.Reason = "unlisted"
			g.Headline = "Unlisted account"
			g.Detail = "Claude Code is on an account llmpilot doesn't watch."
			g.Next = &GlanceNext{Text: "Add it to see its limits and switch from it.", Action: "add_account", Label: "Add Account…"}
			g.Line, g.LinePrivate = "unlisted account · add it in llmpilot", "unlisted account · add it in llmpilot"
		} else {
			g.Reason = "unknown"
			g.Headline = "Not watching"
			g.Detail = "Claude Code isn't signed in to an account llmpilot watches."
			g.Line, g.LinePrivate = "llmpilot: no account", "llmpilot: no account"
		}
		g.Spoken = "llmpilot, " + spoken(strings.ToLower(g.Headline))
		g.base, g.basePrivate = g.Line, g.LinePrivate
		return g
	}
	g.AccountID, g.Label = active.acct.ID, active.acct.Label
	name, pname := active.acct.Label, in.privateLabel(active.acct.ID)
	g.Binding = binding(active, now)
	if active.snap != nil {
		g.AsOf = active.snap.AsOf
	}
	remaining := 1.0
	if g.Binding != nil {
		remaining = clamp01(1 - g.Binding.Percent/100)
	}

	// --- Not watching: nothing live to stand on.
	switch {
	case active.quarantined:
		g.State, g.Reason = GlanceNotWatching, "signed_out"
		g.Headline = "Signed out"
		g.Detail = name + "'s sign-in expired. Sign in again to see its limits."
		g.Line, g.LinePrivate = name+" signed out", pname+" signed out"
	case active.snap == nil:
		g.State, g.Reason = GlanceNotWatching, "reading"
		g.Headline = "Reading limits…"
		g.Line, g.LinePrivate = name+" …", pname+" …"
	case active.stale || now.Sub(active.snap.AsOf) > in.params.MaxSnapshotAge:
		g.State, g.Reason = GlanceNotWatching, "stale"
		g.Headline = "Not watching"
		g.Detail = "These numbers are from " + clock(active.snap.AsOf, now, in.loc) + ". llmpilot keeps trying on its own."
		fig := ""
		if g.Binding != nil {
			fig = " · " + pct(g.Binding.Percent)
		}
		stamp := " · as of " + agoCompact(active.snap.AsOf, now)
		g.Line, g.LinePrivate = "~ "+name+fig+stamp, "~ "+pname+fig+stamp
		g.base, g.basePrivate = name+fig, pname+fig
	}
	if g.State == GlanceNotWatching {
		if g.base == "" {
			g.base, g.basePrivate = g.Line, g.LinePrivate
		}
		g.Icon = GlanceIcon{Glyph: "drained", Remaining: remaining}
		g.Spoken = "llmpilot, " + name + ", " + spoken(strings.ToLower(g.Headline))
		return g
	}

	p := in.params
	ready := in.bestReady()
	if ready != nil {
		g.Ready = ready.acct.ID
	} else if nr, at := in.firstReady(); nr != nil {
		t := at
		g.ReadyAt, g.ReadyNext = &t, nr.acct.ID
	}
	readyWord := func(priv bool) string {
		if ready == nil {
			return ""
		}
		if priv {
			return " · " + in.privateLabel(ready.acct.ID) + " ready"
		}
		return " · " + ready.acct.Label + " ready"
	}
	noRoom := func() string {
		if len(in.accounts) < 2 {
			return "" // with one account there's no "other" to speak of
		}
		if g.ReadyAt != nil {
			return "No account has room until " + clock(*g.ReadyAt, now, in.loc) + " (" + in.label(g.ReadyNext) + ")."
		}
		return "No other account has room."
	}
	stamp := active.snap.AsOf

	// --- Stopped: at a limit that stops Claude.
	if hit := atWall(active, now); hit != nil {
		g.State = GlanceStopped
		g.WallLimit = limitOf(active, *hit)
		g.Headline = "Out until it resets"
		back := ""
		if hit.ResetsAt != nil {
			t := *hit.ResetsAt
			g.BackAt = &t
			back = clock(t, now, in.loc)
			g.Detail = "Back at " + back + " · Claude Code waits until then on " + name
			g.Icon = GlanceIcon{Glyph: "text", Text: shortClock(t, now, in.loc)}
		} else {
			g.Detail = "Claude Code waits on " + name + " until this limit resets"
			g.Icon = GlanceIcon{Glyph: "text", Text: "!"}
		}
		if ready != nil {
			g.Next = &GlanceNext{
				Text:   ready.acct.Label + " is ready · " + roomLeft(ready, now) + " left",
				Action: "switch", Label: "Switch to " + ready.acct.Label, Target: ready.acct.ID,
			}
		} else {
			g.Next = nextOrNil(noRoom())
		}
		backS := ""
		if back != "" {
			backS = " · back " + shortClock(*g.BackAt, now, in.loc)
		}
		g.Line = name + " at limit" + backS + readyWord(false)
		g.LinePrivate = pname + " at limit" + backS + readyWord(true)
		g.Spoken = "llmpilot, " + name + ", at the limit" + strings.ReplaceAll(spoken(backS), " · back", ", back at")
		g.base, g.basePrivate = g.Line, g.LinePrivate
		g.Gauge = in.gauge(g, "warn")
		return g
	}

	// --- The wall: the earliest projected 100% of a limit that stops Claude.
	var wall *time.Time
	for _, b := range openBuckets(active.snap, now) {
		if !stopsClaude(b) {
			continue
		}
		if l := limitOf(active, b); l.WallAt != nil && (wall == nil || l.WallAt.Before(*wall)) {
			w := *l.WallAt
			wall = &w
			g.WallLimit = l
		}
	}
	if wall != nil {
		w := in.stuck("wall|"+active.acct.ID, roundClock(*wall, now), stamp)
		wall = &w
		g.WallAt = wall
	}

	// --- The planned switch (or the one it would make).
	var planned *PlannedSwitch
	if leave, ok := p.LeaveAt(active.candidate()); ok && ready != nil {
		at := leave
		if !in.lastSwitch.IsZero() && in.lastSwitch.Add(p.Cooldown).After(at) {
			at = in.lastSwitch.Add(p.Cooldown)
		}
		if wall == nil || at.Before(*wall) {
			if at.Before(now) {
				at = now
			}
			at = in.stuck("switch|"+active.acct.ID, roundClock(at, now), stamp)
			planned = &PlannedSwitch{From: active.acct.ID, To: ready.acct.ID, At: at}
		}
	}
	if planned != nil {
		if in.moving() {
			g.Switch = planned
		} else if in.autopilot == "free" || in.autopilot == "off" {
			g.Would = planned
		}
	}

	moving := in.moving() && g.Switch != nil
	untilWall := time.Duration(-1)
	if wall != nil {
		untilWall = wall.Sub(now)
	}

	// --- Headline and detail: the shared meter line.
	g.Detail = meterLine(g.Binding, now, in.loc)

	// runsOut is the verdict when the wall comes before the reset: how
	// early, which says both "you will run out" and "by how much".
	runsOut := func() string { return "Runs out " + whenWords(*wall, now, in.loc) }
	tone := ""

	needsYou := wall != nil && untilWall <= needsYouLead && !moving
	switch {
	case needsYou:
		g.State = GlanceNeedsYou
		g.Headline, tone = "Runs out in "+approx+approxDuration(untilWall), "warn"
		g.Icon = GlanceIcon{Glyph: "text", Text: compactDuration(untilWall), Remaining: remaining}
		held := g.Hold != nil
		switch {
		case ready != nil && held:
			g.Next = &GlanceNext{
				Text:   "You held the switch to " + ready.acct.Label + ". You'll get one heads-up 10 min before the wall.",
				Action: "switch", Label: "Switch to " + ready.acct.Label, Target: ready.acct.ID,
			}
		case ready != nil:
			g.Next = &GlanceNext{
				Text:   ready.acct.Label + " is ready · " + roomLeft(ready, now) + " left",
				Action: "switch", Label: "Switch to " + ready.acct.Label, Target: ready.acct.ID,
			}
		default:
			g.Next = nextOrNil(noRoom())
		}
		wl := " · wall " + approx + approxClock(*wall, now, in.loc)
		g.Line = name + wl + readyWord(false)
		g.LinePrivate = pname + wl + readyWord(true)
	default:
		g.State = GlanceCovered
		g.Icon = GlanceIcon{Glyph: "ring", Remaining: remaining}
		g.Line, g.LinePrivate = in.figureLine(active, false), in.figureLine(active, true)
		switch {
		case fresh(active, now):
			g.Headline, g.Fresh, tone = "Fresh 5-hour window", true, "ok"
			g.Detail = "Your next message starts a full 5 hours"
		case in.autopilot == "on" && in.moving():
			end, hops, ok := in.runway(active)
			switch {
			case ok:
				e := in.stuck("covered|"+active.acct.ID, roundClock(end, now), stamp)
				g.CoveredUntil = &e
				g.Headline, tone = lastsUntil(e, now, in.loc), "ok"
			case wall != nil && ready == nil:
				// Nothing burning right now, but a weekly wall is still
				// coming at the week's pace, and no account can take
				// over: that wall is where the cover ends.
				g.CoveredUntil = wall
				g.Headline, tone = runsOut(), "warn"
			case len(hops) > 0:
				// The fleet carries Claude past the simulation's horizon:
				// say how far it can honestly see, not "until it resets"
				// (which account's reset, in a relay?).
				g.Headline, tone = "Lasts "+approxDuration(runwayHorizon)+" or more", "ok"
			case wall != nil && ready != nil:
				// A wall is coming (at the week's pace, nothing burning
				// now) and the autopilot has somewhere to go: say the
				// handoff, not a calm "lasts" over a wall.
				g.Headline, tone = in.label(ready.acct.ID)+" takes over "+whenWords(*wall, now, in.loc), "info"
			default:
				g.Headline, tone = "Lasts until it resets", "ok"
			}
		case wall != nil:
			g.Headline, tone = runsOut(), "warn"
		case g.Binding != nil && g.Binding.Projected == nil && g.Binding.Percent > 0:
			g.Headline = "Pace shows after a few minutes of use"
			if g.Binding.ResetsAt != nil {
				g.Detail = "Resets " + clock(*g.Binding.ResetsAt, now, in.loc) + " · pace shows after a few minutes of use"
			}
		default:
			g.Headline, tone = "Lasts until it resets", "ok"
		}
		if g.Switch != nil && g.Switch.At.Sub(now) <= announceLead {
			g.State = GlanceHandoff
			g.Icon.Glyph = "handoff"
			to := in.label(g.Switch.To)
			when := approx + approxClock(g.Switch.At, now, in.loc)
			text := "→ " + to + " at " + when
			g.Headline, tone = "Switching to "+to+" "+whenWords(g.Switch.At, now, in.loc), "info"
			if !g.Switch.At.After(now) {
				text = "Switching to " + to + "…"
				g.Headline = text
			}
			if wall != nil {
				text += " · " + name + " is " + approx + approxDuration(untilWall) + " from its limit"
			}
			g.Next = &GlanceNext{Text: text, Action: "hold", Label: "Hold"}
			g.Line = name + " → " + to + " " + when
			g.LinePrivate = pname + " → " + in.privateLabel(g.Switch.To) + " " + when
		}
	}
	g.Gauge = in.gauge(g, tone)

	// --- Lower-priority Next lines, only when nothing more urgent claims it.
	if g.Next == nil && g.Recent != nil {
		g.Next = &GlanceNext{
			Text:   "Switched from " + in.label(g.Recent.From) + " at " + clock(g.Recent.At, now, in.loc),
			Action: "switch_back", Label: "Switch Back", Target: g.Recent.From,
		}
	}
	if g.Next == nil && g.Hold != nil {
		// Far from the wall, the useful action is taking the hold back.
		text := "You held the next switch. The autopilot stays off " + name + " until " + clock(g.Hold.Until, now, in.loc) + "."
		if ready != nil {
			text = "You held the switch to " + ready.acct.Label + ". You'll get one heads-up 10 min before the wall."
		}
		g.Next = &GlanceNext{Text: text, Action: "release_hold", Label: "Undo Hold"}
	}
	if g.Next == nil && in.autopilot == "paused" && in.pausedUntil != nil {
		g.Next = &GlanceNext{Text: "Autopilot paused until " + clock(*in.pausedUntil, now, in.loc), Action: "resume", Label: "Resume"}
	}
	if in.autopilot == "paused" && g.State == GlanceCovered {
		g.Icon.Glyph = "paused"
	}
	g.base, g.basePrivate = g.Line, g.LinePrivate
	if g.Binding != nil && now.Sub(active.snap.AsOf) > staleStampAfter {
		g.Detail = strings.TrimSpace(g.Detail + " · as of " + ago(active.snap.AsOf, now))
		if g.Gauge != nil {
			// The popover draws the gauge, not Detail: the age rides there.
			g.Gauge.Resets = joinDot(g.Gauge.Resets, "as of "+ago(active.snap.AsOf, now))
			g.Gauge.Stamp = "as of " + ago(active.snap.AsOf, now)
		}
		g.Line, g.LinePrivate = "~ "+g.Line+" · as of "+agoCompact(active.snap.AsOf, now), "~ "+g.LinePrivate+" · as of "+agoCompact(active.snap.AsOf, now)
	}
	g.Spoken = "llmpilot, " + name + ", " + spoken(strings.ToLower(g.Headline))
	return g
}

// figureLine is an account's calm status line phrase: "rin · 86% · resets
// 16:56", "ali · wk 60% · resets Wed", "rin · fresh".
func (in *glanceInputs) figureLine(a *glanceAccount, priv bool) string {
	now := in.now
	n := a.acct.Label
	if priv {
		n = in.privateLabel(a.acct.ID)
	}
	if fresh(a, now) {
		return n + " · fresh"
	}
	l := binding(a, now)
	if l == nil {
		return n
	}
	fig := pct(l.Percent)
	if short := limitShort(l.Kind, l.Scope); short != "" {
		fig = short + " " + fig
	}
	s := n + " · " + fig
	if l.ResetsAt != nil {
		s += " · resets " + shortClock(*l.ResetsAt, now, in.loc)
	}
	return s
}

// meterLine is the shared caption under every headline: "86% of the
// 5-hour limit used · resets 16:56".
func meterLine(l *GlanceLimit, now time.Time, loc *time.Location) string {
	if l == nil {
		return ""
	}
	s := pct(l.Percent) + " of the " + l.Name + " used"
	if l.ResetsAt != nil {
		s += " · resets " + clock(*l.ResetsAt, now, loc)
	}
	return s
}

// roomLeft is a ready account's room on its fullest limit: "93% of its
// 5-hour limit".
func roomLeft(a *glanceAccount, now time.Time) string {
	l := binding(a, now)
	if l == nil {
		return "all of its limits"
	}
	left := 100 - l.Percent
	if left < 0 {
		left = 0
	}
	return pct(left) + " of its " + l.Name
}

// nextOrNil is an information-only Next line, or none when there's
// nothing to say.
func nextOrNil(text string) *GlanceNext {
	if text == "" {
		return nil
	}
	return &GlanceNext{Text: text}
}

// leftOf names a limit in the gauge's words: "left this week", "of Fable
// left this week", "left in this 5-hour window".
func leftOf(l *GlanceLimit) string {
	switch {
	case l == nil:
		return ""
	case l.Scope != "":
		return "of " + l.Scope + " left this week"
	case isWeekly(l.Kind):
		return "left this week"
	case isSession(l.Kind):
		return "left in this 5-hour window"
	default:
		return "left of the " + l.Name
	}
}

// gauge is the popover's picture of a settled glance: what's left of the
// limit that matters (the one you're out on, when stopped; the one that
// runs out, when one does), the headline's tone, and that limit's reset.
func (in *glanceInputs) gauge(g *Glance, tone string) *GlanceGauge {
	l := g.Binding
	if g.WallLimit != nil && (g.State == GlanceStopped || g.WallAt != nil) {
		l = g.WallLimit
	}
	if l == nil {
		return nil
	}
	gg := &GlanceGauge{Left: math.Max(0, math.Min(100, 100-l.Percent)), Of: leftOf(l), Tone: tone, Kind: l.Kind, Scope: l.Scope}
	if l.ResetsAt != nil && l.ResetsAt.After(in.now) {
		gg.Resets = "Resets " + dayClock(*l.ResetsAt, in.now, in.loc) + " · in " + approxDuration(l.ResetsAt.Sub(in.now))
	}
	return gg
}

// dayClock is a known moment that always names its day: "today 16:56",
// "Wed 04:10", and a date past the coming week ("4 Dec 19:00") — a bare
// "04:10" leaves you guessing whether that's today or tomorrow.
func dayClock(t, now time.Time, loc *time.Location) string {
	lt, ln := t.In(loc), now.In(loc)
	switch {
	case lt.Year() == ln.Year() && lt.YearDay() == ln.YearDay():
		return "today " + lt.Format("15:04")
	case t.Sub(now) < 6*24*time.Hour:
		return lt.Format("Mon 15:04")
	default:
		return lt.Format("2 Jan 15:04")
	}
}

// lastsUntil is the fleet's cover in plain words: "Lasts until ≈ 15:30",
// "Lasts until tonight ≈ 23:00", "Lasts until tomorrow ≈ 08:00", "Lasts ≈
// 40 min more" within the hour.
func lastsUntil(e, now time.Time, loc *time.Location) string {
	if e.Sub(now) < time.Hour {
		return "Lasts " + approx + approxDuration(e.Sub(now)) + " more"
	}
	return "Lasts until " + strings.TrimPrefix(whenWords(e, now, loc), "today ")
}

// whenWords is a forecast moment in plain words: a countdown within the
// hour ("in ≈ 40 min"); a day word and the time within a day ("today ≈
// 15:30", "tonight ≈ 20:30", "tomorrow ≈ 05:30"); a day and a part of it
// further out ("tomorrow night", "Thu afternoon"), a date from a week on
// ("16 Nov morning") — never minute precision a forecast can't keep. The
// small hours belong to the night before: Wed 02:00 is Tuesday night.
func whenWords(t, now time.Time, loc *time.Location) string {
	d := t.Sub(now)
	if d < time.Hour {
		return "in " + approx + approxDuration(d)
	}
	lt := t.In(loc)
	day := lt
	if lt.Hour() < 5 {
		day = lt.AddDate(0, 0, -1)
	}
	days := dayDiff(now.In(loc), day, loc)
	if d < 24*time.Hour {
		hm := approx + lt.Format("15:04")
		switch {
		case days <= 0 && (lt.Hour() >= 17 || lt.Hour() < 5):
			return "tonight " + hm
		case days <= 0:
			return "today " + hm
		default:
			return "tomorrow " + hm
		}
	}
	part := "night"
	switch h := lt.Hour(); {
	case h >= 5 && h < 12:
		part = "morning"
	case h >= 12 && h < 17:
		part = "afternoon"
	case h >= 17 && h < 22:
		part = "evening"
	}
	switch {
	case days == 1:
		return "tomorrow " + part
	case days < 7:
		return day.Format("Mon") + " " + part
	default:
		return day.Format("2 Jan") + " " + part
	}
}

// dayDiff is how many calendar days b's date is after a's, in loc
// (rounded, so a DST day of 23 or 25 hours still counts as one).
func dayDiff(a, b time.Time, loc *time.Location) int {
	start := func(x time.Time) time.Time { return time.Date(x.Year(), x.Month(), x.Day(), 0, 0, 0, 0, loc) }
	return int(math.Round(start(b).Sub(start(a)).Hours() / 24))
}

func clamp01(f float64) float64 {
	switch {
	case f < 0:
		return 0
	case f > 1:
		return 1
	}
	return f
}

// --- fleet runway ---------------------------------------------------------

// simBucket is one limit inside the runway simulation.
type simBucket struct {
	key     string
	stops   bool // 100% stops Claude (not a per-model limit)
	session bool
	pct     float64
	reset   time.Time // zero: no window open (5-hour) or no reset known
}

type simLane struct {
	id         string
	switchable bool
	scale      float64
	buckets    []simBucket
}

// runway simulates the autopilot carrying the user across the fleet at the
// active account's current pace and reports when they'd first be stopped —
// "Covered until". ok is false when there is no pace to project from, or
// the fleet outlasts the horizon.
// runwayHop is a switch inside the runway simulation: from At, the
// autopilot has Claude on AccountID.
type runwayHop struct {
	At        time.Time
	AccountID string
}

func (in *glanceInputs) runway(active *glanceAccount) (time.Time, []runwayHop, bool) {
	p := in.params
	burn := map[string]float64{}
	any := false
	for _, b := range openBuckets(active.snap, in.now) {
		if r, ok := active.burn[pilotapi.BucketKey(b.Kind, b.Scope)]; ok {
			burn[pilotapi.BucketKey(b.Kind, b.Scope)] = r
			if stopsClaude(b) && r >= 0.01 {
				any = true
			}
		}
	}
	if !any {
		return time.Time{}, nil, false
	}
	start := active.snap.AsOf
	lanes := make([]simLane, 0, len(in.accounts))
	cur := -1
	for i := range in.accounts {
		a := &in.accounts[i]
		if a.snap == nil {
			continue
		}
		isActive := a.acct.ID == in.activeID
		// The account you start on is switchable too: once its window
		// resets, the autopilot can come back to it (review P1).
		lane := simLane{
			id:         a.acct.ID,
			switchable: !a.acct.Pinned && !a.stale && !a.quarantined && (isActive || p.Fresh(in.now, a.snap)),
			scale:      1,
		}
		if !isActive && active.tier > 0 && a.tier > 0 {
			lane.scale = float64(active.tier) / float64(a.tier)
		}
		if !isActive && !lane.switchable {
			continue
		}
		have := map[string]bool{}
		for _, b := range openBuckets(a.snap, start) {
			sb := simBucket{key: pilotapi.BucketKey(b.Kind, b.Scope), stops: stopsClaude(b), session: isSession(b.Kind), pct: b.Percent}
			if b.ResetsAt != nil {
				sb.reset = *b.ResetsAt
			}
			have[sb.key] = true
			lane.buckets = append(lane.buckets, sb)
		}
		// A limit the pace burns but this account doesn't report open — a
		// fresh 5-hour window, most often — starts at 0% with no window.
		for key := range burn {
			if have[key] {
				continue
			}
			kind, scope, _ := strings.Cut(key, "|")
			lane.buckets = append(lane.buckets, simBucket{key: key, stops: scope == "", session: isSession(kind)})
		}
		if isActive {
			cur = len(lanes)
		}
		lanes = append(lanes, lane)
	}
	if cur < 0 {
		return time.Time{}, nil, false
	}
	var hops []runwayHop
	util := func(l *simLane) float64 {
		m := 0.0
		for _, b := range l.buckets {
			if b.pct > m {
				m = b.pct
			}
		}
		return m
	}
	for t := start.Add(time.Minute); t.Sub(start) <= runwayHorizon; t = t.Add(time.Minute) {
		for li := range lanes {
			for bi := range lanes[li].buckets {
				b := &lanes[li].buckets[bi]
				if b.reset.IsZero() || t.Before(b.reset) {
					continue
				}
				b.pct = 0
				if b.session {
					b.reset = time.Time{} // the next window opens on first use
				} else {
					b.reset = b.reset.Add(weekLength)
				}
			}
		}
		l := &lanes[cur]
		for bi := range l.buckets {
			b := &l.buckets[bi]
			r := burn[b.key] * l.scale
			if r <= 0 {
				continue
			}
			b.pct += r
			if b.session && b.reset.IsZero() {
				b.reset = t.Add(sessionLength)
			}
		}
		leave := false
		for _, b := range l.buckets {
			at := p.Threshold
			if r, ok := burn[b.key]; ok && p.Adaptive {
				at = p.LeavePercent(r*l.scale, 0)
			}
			if p.Adaptive && !b.reset.IsZero() && b.reset.Sub(t) <= p.RunwayFloor {
				continue
			}
			if b.pct >= at {
				leave = true
			}
		}
		if leave {
			next, nextU := -1, 0.0
			for li := range lanes {
				if li == cur || !lanes[li].switchable {
					continue
				}
				if u := util(&lanes[li]); u < p.Threshold && (next < 0 || u < nextU) {
					next, nextU = li, u
				}
			}
			if next >= 0 {
				cur = next
				hops = append(hops, runwayHop{At: t, AccountID: lanes[cur].id})
				continue
			}
		}
		for _, b := range l.buckets {
			if b.stops && b.pct >= 100 {
				return t, hops, true
			}
		}
	}
	return time.Time{}, hops, false
}
