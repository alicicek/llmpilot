package daemon

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/alicicek/llmpilot/internal/store"
	"github.com/alicicek/llmpilot/pilotapi"
)

func TestWeekLedgerCountsRisesPerDay(t *testing.T) {
	l := weekLedger{}
	reset := gNow.Add(4 * 24 * time.Hour)
	wk := func(p float64, r time.Time) []store.Bucket {
		rr := r
		return []store.Bucket{{Kind: "weekly_all", Percent: p, ResetsAt: &rr}, {Kind: "session", Percent: 50}}
	}
	l.record("rin", wk(30, reset), gNow, time.UTC) // baseline, not a rise
	l.record("rin", wk(34, reset), gNow.Add(time.Hour), time.UTC)
	l.record("rin", wk(37, reset), gNow.Add(2*time.Hour), time.UTC)
	l.record("rin", wk(40, reset), gNow.Add(24*time.Hour), time.UTC)
	days := l["rin"][pilotapi.BucketKey("weekly_all", "")].Days
	if days["2026-11-02"] != 7 || days["2026-11-03"] != 3 {
		t.Fatalf("days = %v, want 7 on the 2nd and 3 on the 3rd", days)
	}
	// A new window counts its whole percent as used since it opened.
	next := reset.Add(7 * 24 * time.Hour)
	l.record("rin", wk(5, next), gNow.Add(5*24*time.Hour), time.UTC)
	if got := l["rin"][pilotapi.BucketKey("weekly_all", "")].Days["2026-11-07"]; got != 5 {
		t.Errorf("new window day = %v, want 5", got)
	}
	if _, ok := l["rin"][pilotapi.BucketKey("session", "")]; ok {
		t.Error("the 5-hour window is not a weekly limit")
	}
	// Five weeks on, old days are dropped.
	l.record("rin", wk(6, next), gNow.Add(40*24*time.Hour), time.UTC)
	if _, ok := l["rin"][pilotapi.BucketKey("weekly_all", "")].Days["2026-11-02"]; ok {
		t.Error("days past five weeks must be dropped")
	}
}

func TestComputeWeek(t *testing.T) {
	in := gInputs("rin", "on",
		gAcct("rin", false, session(40, 2*time.Hour), weekly(37, 4*24*time.Hour)),
		gAcct("kai", false, session(10, 2*time.Hour), weekly(61, 30*time.Hour)),
		gAcct("mara", true, weekly(88, 2*24*time.Hour)),
	)
	ledger := weekLedger{"rin": {pilotapi.BucketKey("weekly_all", ""): {Last: 37, Days: map[string]float64{"2026-11-01": 12}}}}
	w := computeWeek(in, ledger)
	if len(w.Days) != 7 || !w.Days[3].Today || w.Days[3].Date != "2026-11-02" {
		t.Fatalf("days = %+v", w.Days)
	}
	if w.Range != "Fri 30 Oct – Thu 5 Nov" {
		t.Errorf("range = %q", w.Range)
	}
	if len(w.Rows) != 3 || w.Rows[0].AccountID != "rin" || w.Rows[2].AccountID != "mara" {
		t.Fatalf("rows must keep the user's order: %+v", w.Rows)
	}
	if w.DailyPoints["2026-11-01"] != 12 {
		t.Errorf("daily points = %v", w.DailyPoints)
	}
	if w.Rows[0].Days["2026-11-01"] != 12 {
		t.Errorf("rin's ledger day missing: %+v", w.Rows[0].Days)
	}
	if w.UseFirst != "kai" || !strings.HasPrefix(w.UseFirstDetail, "39% left, expires ") {
		t.Errorf("use first = %q / %q", w.UseFirst, w.UseFirstDetail)
	}
	if !strings.HasSuffix(w.Budget, " accounts a day") {
		t.Errorf("budget = %q", w.Budget)
	}
	// mara is watched: never the one to use first, never in the budget.
	for _, r := range w.Rows {
		if r.AccountID == "mara" && !r.Watched {
			t.Error("mara must read as watched")
		}
	}
}

func TestWeekEndpointFromRealPolls(t *testing.T) {
	st := testStore(t)
	reset := time.Now().Add(4 * 24 * time.Hour).UTC()
	weeklyPct := 30.0
	d := &Daemon{
		Store: st, AllowFastPoll: true, PollInterval: time.Hour,
		Fetch: func(context.Context, store.Account) ([]store.Bucket, error) {
			return []store.Bucket{{Kind: "weekly_all", Percent: weeklyPct, ResetsAt: &reset}}, nil
		},
		Active: func(context.Context) string { return "a" },
	}
	d.init()
	accs, _ := st.Accounts()
	d.pollOne(context.Background(), accs[0])
	weeklyPct = 36
	d.pollOne(context.Background(), accs[0])
	if err := st.AppendEvent(store.Event{Kind: "autoswitch", AccountID: "b", Message: "Switched to b"}); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(withToken(d))
	defer srv.Close()
	var w Week
	resp, body := doAuthed(t, http.MethodGet, srv.URL+"/v1/week", "", "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /v1/week: %d %s", resp.StatusCode, body)
	}
	if err := json.Unmarshal([]byte(body), &w); err != nil {
		t.Fatal(err)
	}
	today := time.Now().Format("2006-01-02")
	if w.DailyPoints[today] != 6 {
		t.Errorf("today's points = %v, want 6 (30 → 36)", w.DailyPoints)
	}
	if len(w.Rows) != 2 || w.Rows[0].Days[today] != 6 {
		t.Errorf("rows = %+v", w.Rows)
	}
	if w.Record == nil || w.Record.Switches != 1 {
		t.Errorf("record = %+v", w.Record)
	}
}
