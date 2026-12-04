package daemon

import (
	"encoding/json"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/alicicek/llmpilot/internal/store"
	"github.com/alicicek/llmpilot/pilotapi"
)

// The Week view's data (design v2): each day's share of every weekly limit,
// from Anthropic's own percentages — never estimated from tokens. The
// daemon keeps a small ledger (cache/week.json) it updates on every poll:
// for each account's weekly limit, how many percentage points it rose on
// each local day. It starts the day llmpilot started watching; days before
// that are honestly empty.

// weekKeepDays bounds the ledger: five weeks — a 7-day axis, plus the four
// weeks the limit-change detector compares against.
const weekKeepDays = 35

// weekBucket is one weekly limit's running state and its per-day rises.
type weekBucket struct {
	Last  float64            `json:"last"`
	Reset *time.Time         `json:"reset,omitempty"`
	Days  map[string]float64 `json:"days"` // "2006-01-02" local → points used
}

// weekLedger is cache/week.json: account → BucketKey → bucket. It holds
// percentages, reset times and dates only.
type weekLedger map[string]map[string]*weekBucket

func weekPath(home string) string { return filepath.Join(home, "cache", "week.json") }

func loadWeek(home string) weekLedger {
	data, err := os.ReadFile(weekPath(home))
	if err != nil {
		return weekLedger{}
	}
	var l weekLedger
	if json.Unmarshal(data, &l) != nil || l == nil {
		return weekLedger{}
	}
	return l
}

// record folds one snapshot's weekly limits into the ledger. A rise in the
// same window counts to today; a new window (reset moved, percent fell)
// counts its whole percent, which is what was used since it opened.
func (l weekLedger) record(accountID string, buckets []store.Bucket, now time.Time, loc *time.Location) bool {
	changed := false
	day := now.In(loc).Format("2006-01-02")
	for _, b := range buckets {
		if !isWeekly(b.Kind) && b.Kind != "weekly_scoped" {
			continue
		}
		key := pilotapi.BucketKey(b.Kind, b.Scope)
		if l[accountID] == nil {
			l[accountID] = map[string]*weekBucket{}
		}
		wb := l[accountID][key]
		if wb == nil {
			// First sight: the baseline, not a rise — what was used before
			// llmpilot watched is not today's.
			l[accountID][key] = &weekBucket{Last: b.Percent, Reset: b.ResetsAt, Days: map[string]float64{}}
			changed = true
			continue
		}
		newWindow := b.Percent < wb.Last ||
			(b.ResetsAt != nil && wb.Reset != nil && b.ResetsAt.Sub(*wb.Reset) > time.Hour)
		rise := b.Percent - wb.Last
		if newWindow {
			rise = b.Percent
		}
		if rise > 0 {
			wb.Days[day] = math.Round((wb.Days[day]+rise)*10) / 10
			changed = true
		}
		if wb.Last != b.Percent || !sameTime(wb.Reset, b.ResetsAt) {
			wb.Last, wb.Reset = b.Percent, b.ResetsAt
			changed = true
		}
		cutoff := now.In(loc).AddDate(0, 0, -weekKeepDays).Format("2006-01-02")
		for d := range wb.Days {
			if d < cutoff {
				delete(wb.Days, d)
				changed = true
			}
		}
	}
	return changed
}

func sameTime(a, b *time.Time) bool {
	switch {
	case a == nil || b == nil:
		return a == b
	default:
		return a.Equal(*b)
	}
}

// recordWeek updates the ledger after a poll. Failures are logged, never
// fatal: the Week view degrades to fewer bars.
func (d *Daemon) recordWeek(accountID string, buckets []store.Bucket, now time.Time) {
	d.weekMu.Lock()
	defer d.weekMu.Unlock()
	l := loadWeek(d.Store.Home())
	if !l.record(accountID, buckets, now, time.Local) {
		return
	}
	if err := store.WriteJSONAtomic(weekPath(d.Store.Home()), l); err != nil {
		d.Log.Warn("write week ledger", "err", err)
	}
}

// WeekDay is one day on the Week axis.
type WeekDay struct {
	Date  string `json:"date"` // "2006-01-02" local
	Label string `json:"label"`
	Today bool   `json:"today,omitempty"`
}

// WeekRow is one account's week: its binding weekly limit, each day's
// points, and where 100% lands at this week's pace.
type WeekRow struct {
	AccountID string             `json:"account_id"`
	Label     string             `json:"label"`
	Watched   bool               `json:"watched,omitempty"`
	Limit     *GlanceLimit       `json:"limit,omitempty"`
	Days      map[string]float64 `json:"days"`
	// WallBand is the day (or two days) 100% lands at this pace: "Sun–Mon".
	WallBand string `json:"wall_band,omitempty"`
	// WallBefore is whether that lands before the reset — the band only
	// means "you'll be stopped" then.
	WallBefore bool   `json:"wall_before,omitempty"`
	Caption    string `json:"caption"`
	// WeeklyOnly marks an account with no 5-hour limit.
	WeeklyOnly bool `json:"weekly_only,omitempty"`
}

// Week is GET /v1/week.
type Week struct {
	Range    string    `json:"range"`
	Days     []WeekDay `json:"days"`
	Rows     []WeekRow `json:"rows"`
	Headline string    `json:"headline"`
	Detail   string    `json:"detail"`
	// UseFirst: the switchable account whose weekly quota expires soonest
	// with room left.
	UseFirst       string `json:"use_first,omitempty"`
	UseFirstDetail string `json:"use_first_detail,omitempty"`
	// Budget: accounts' worth of weekly limit you can use per day and still
	// stay under every limit ("≈ 1.4 accounts a day").
	Budget       string `json:"budget,omitempty"`
	BudgetDetail string `json:"budget_detail,omitempty"`
	// DailyPoints is every account's all-models weekly limit, summed per
	// local day over the whole ledger — the limit-change detector's
	// denominator (tokens per 1%).
	DailyPoints map[string]float64 `json:"daily_points"`
	// Record is History's track record for the same week.
	Record *Record `json:"record,omitempty"`
}

// weeklyLimit is an account's binding weekly limit: the fullest of its
// weekly limits (all models or one model's).
func weeklyLimit(a *glanceAccount, now time.Time) *GlanceLimit {
	var best *GlanceLimit
	for _, b := range openBuckets(a.snap, now) {
		if !isWeekly(b.Kind) && b.Kind != "weekly_scoped" {
			continue
		}
		l := limitOf(a, b)
		if best == nil || l.Percent > best.Percent {
			best = l
		}
	}
	return best
}

// dayBand renders where 100% lands as a day, or a two-day band when the
// projection straddles midnight's uncertainty: "Sun" / "Sun–Mon".
func dayBand(t, now time.Time, loc *time.Location) string {
	lo, hi := t.Add(-6*time.Hour).In(loc), t.Add(6*time.Hour).In(loc)
	if lo.Format("2006-01-02") == hi.Format("2006-01-02") {
		return lo.Format("Mon")
	}
	return lo.Format("Mon") + "–" + hi.Format("Mon")
}

// computeWeek builds the Week view from the glance inputs and the ledger.
func computeWeek(in glanceInputs, ledger weekLedger) Week {
	now, loc := in.now, in.loc
	if loc == nil {
		loc = time.Local
	}
	w := Week{Rows: []WeekRow{}, DailyPoints: map[string]float64{}}
	for _, byKey := range ledger {
		for key, wb := range byKey {
			if kind, scope, _ := strings.Cut(key, "|"); scope != "" || !isWeekly(kind) {
				continue // per-model limits overlap the all-models one
			}
			for d, v := range wb.Days {
				w.DailyPoints[d] = math.Round((w.DailyPoints[d]+v)*10) / 10
			}
		}
	}
	start := now.In(loc).AddDate(0, 0, -3)
	for i := 0; i < 7; i++ {
		d := start.AddDate(0, 0, i)
		w.Days = append(w.Days, WeekDay{Date: d.Format("2006-01-02"), Label: d.Format("Mon"), Today: i == 3})
	}
	w.Range = start.Format("Mon 2 Jan") + " – " + start.AddDate(0, 0, 6).Format("Mon 2 Jan")

	type expiring struct {
		a    *glanceAccount
		left float64
		at   time.Time
	}
	var soonest *expiring
	budget, walls := 0.0, 0
	var firstWall *WeekRow
	for i := range in.accounts {
		a := &in.accounts[i]
		row := WeekRow{AccountID: a.acct.ID, Label: a.acct.Label, Watched: a.acct.Pinned, Days: map[string]float64{},
			WeeklyOnly: pilotapi.NoFiveHourLimit(a.snap)}
		row.Limit = weeklyLimit(a, now)
		if row.Limit != nil {
			if wb := ledger[a.acct.ID][pilotapi.BucketKey(row.Limit.Kind, row.Limit.Scope)]; wb != nil {
				for d, v := range wb.Days {
					row.Days[d] = v
				}
			}
			name := "Weekly"
			if row.Limit.Scope != "" {
				name = row.Limit.Scope
			}
			row.Caption = name + " " + pct(row.Limit.Percent)
			if row.Limit.ResetsAt != nil {
				row.Caption += " · resets " + clock(*row.Limit.ResetsAt, now, loc)
			}
			if row.Limit.WallAt != nil {
				row.WallBand, row.WallBefore = dayBand(*row.Limit.WallAt, now, loc), true
				row.Caption = name + " " + pct(row.Limit.Percent) + " · 100% " + approx + row.WallBand
			}
			switchable := !a.acct.Pinned && !a.stale && !a.quarantined
			if switchable && row.Limit.ResetsAt != nil && row.Limit.Percent < 100 {
				left := 100 - row.Limit.Percent
				days := row.Limit.ResetsAt.Sub(now).Hours() / 24
				if days < 0.25 {
					days = 0.25
				}
				budget += left / days / 100
				if soonest == nil || row.Limit.ResetsAt.Before(soonest.at) {
					soonest = &expiring{a: a, left: left, at: *row.Limit.ResetsAt}
				}
				if row.WallBefore {
					walls++
					if firstWall == nil {
						r := row
						firstWall = &r
					}
				}
			}
		} else {
			row.Caption = "No weekly limit reported"
		}
		w.Rows = append(w.Rows, row)
	}

	switch {
	case walls == 0:
		w.Headline = "Lasts all week"
		w.Detail = "At this week's pace, no account you can switch to runs out before its reset"
	case walls == 1 && firstWall != nil:
		w.Headline = firstWall.Label + " runs out " + approx + firstWall.WallBand
		w.Detail = "At this week's pace, before its weekly reset — the others carry on"
	default:
		w.Headline = strconv.Itoa(walls) + " accounts run out this week"
		w.Detail = "At this week's pace, before their weekly resets"
	}
	if soonest != nil {
		w.UseFirst = soonest.a.acct.Label
		w.UseFirstDetail = pct(soonest.left) + " left, expires " + clock(soonest.at, now, loc)
	}
	if budget > 0 {
		w.Budget = approx + trimFloat(budget) + " accounts a day"
		w.BudgetDetail = "keeps everything under its weekly limit"
	}
	return w
}

// trimFloat is one decimal place, without a trailing ".0".
func trimFloat(f float64) string {
	return strconv.FormatFloat(math.Round(f*10)/10, 'f', -1, 64)
}

// handleWeek (GET /v1/week) serves the Week view and History's track record.
func (d *Daemon) handleWeek(w http.ResponseWriter, r *http.Request) {
	if !d.requireAuth(w, r) {
		return
	}
	st, err := d.State(r.Context())
	if err != nil {
		httpError(w, http.StatusInternalServerError, err)
		return
	}
	now := time.Now()
	in := d.glanceInputsFor(r.Context(), st.Accounts, st.ActiveID, now)
	d.weekMu.Lock()
	ledger := loadWeek(d.Store.Home())
	d.weekMu.Unlock()
	wk := computeWeek(in, ledger)
	labels := make(map[string]string, len(st.Accounts))
	for _, a := range st.Accounts {
		labels[a.ID] = a.Label
	}
	if evs, err := d.Store.Events(2000); err == nil {
		rec := computeRecord(evs, labels, now, time.Local)
		wk.Record = &rec
	}
	writeJSON(w, http.StatusOK, wk)
}
