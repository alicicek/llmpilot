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

// capturePolicy records the rule set it was built from and decides like
// fakePolicy — but only while Enabled, the way the engine does.
type capturePolicy struct {
	fakePolicy
	built *[]pilotapi.Params
}

func (c capturePolicy) Decide(now time.Time, activeID string, last time.Time, cands []pilotapi.Candidate) *pilotapi.Decision {
	if !c.params.Enabled {
		return nil
	}
	return c.fakePolicy.Decide(now, activeID, last, cands)
}

func TestMaybeRotateReadsSettingsLive(t *testing.T) {
	d, switched, _ := pilotDaemon(t, nil)
	var built []pilotapi.Params
	d.Pilot = nil
	d.PolicyFor = func(p pilotapi.Params) pilotapi.Policy {
		built = append(built, p)
		return capturePolicy{fakePolicy: fakePolicy{params: p}, built: &built}
	}
	// Off in Settings: the very next decision must see it — no restart.
	if err := d.updateAutopilot(func(c *pilotapi.AutopilotConfig) { c.Disabled = true }); err != nil {
		t.Fatal(err)
	}
	d.maybeRotate(context.Background())
	if len(*switched) != 0 {
		t.Fatalf("autopilot off in Settings still switched: %v", *switched)
	}
	if len(built) != 1 || built[0].Enabled {
		t.Fatalf("policy built from stale rules: %+v", built)
	}
	if err := d.updateAutopilot(func(c *pilotapi.AutopilotConfig) { c.Disabled = false }); err != nil {
		t.Fatal(err)
	}
	d.maybeRotate(context.Background())
	if len(*switched) != 1 {
		t.Fatalf("back on in Settings must switch again: %v", *switched)
	}
}

func TestMaybeRotateHonoursPause(t *testing.T) {
	d, switched, _ := pilotDaemon(t, nil)
	until := time.Now().Add(time.Hour)
	if err := d.updateAutopilot(func(c *pilotapi.AutopilotConfig) { c.PausedUntil = &until }); err != nil {
		t.Fatal(err)
	}
	d.maybeRotate(context.Background())
	if len(*switched) != 0 {
		t.Fatalf("a paused autopilot switched: %v", *switched)
	}
	// The pause ends on its own.
	past := time.Now().Add(-time.Minute)
	if err := d.updateAutopilot(func(c *pilotapi.AutopilotConfig) { c.PausedUntil = &past }); err != nil {
		t.Fatal(err)
	}
	d.maybeRotate(context.Background())
	if len(*switched) != 1 {
		t.Fatalf("a lapsed pause still blocked the switch: %v", *switched)
	}
}

func TestMaybeRotateHonoursHold(t *testing.T) {
	d, switched, _ := pilotDaemon(t, nil)
	d.hold = &Hold{AccountID: "a", Until: time.Now().Add(time.Hour)}
	d.maybeRotate(context.Background())
	if len(*switched) != 0 {
		t.Fatalf("a held switch went ahead: %v", *switched)
	}
	// A hold on another account is not this account's hold.
	d.hold = &Hold{AccountID: "b", Until: time.Now().Add(time.Hour)}
	d.maybeRotate(context.Background())
	if len(*switched) != 1 {
		t.Fatalf("a hold on b blocked a switch away from a: %v", *switched)
	}
}

func TestAutoswitchLeavesAReceiptForSwitchBack(t *testing.T) {
	d, _, _ := pilotDaemon(t, nil)
	d.maybeRotate(context.Background())
	if d.recent == nil || d.recent.From != "a" || d.recent.To != "b" {
		t.Fatalf("receipt = %+v", d.recent)
	}
	evs, _ := d.Store.Events(0)
	if len(evs) != 1 || !strings.HasPrefix(evs[0].Message, "Switched to b · a reached 95% of its 5-hour limit · b had 90% left") {
		t.Fatalf("event = %+v", evs)
	}
}

func switchBackServer(t *testing.T) (*Daemon, *httptest.Server, *string, *[]string) {
	t.Helper()
	d, switched, _ := pilotDaemon(t, nil)
	active := "b"
	d.Active = func(context.Context) string { return active }
	inner := d.Switch
	d.Switch = func(ctx context.Context, id string) error {
		if err := inner(ctx, id); err != nil {
			return err
		}
		active = id // a real switch moves Claude Code
		return nil
	}
	now := time.Now()
	d.recent = &SwitchReceipt{From: "a", To: "b", At: now, BackUntil: now.Add(switchBackFor)}
	srv := httptest.NewServer(withToken(d))
	t.Cleanup(srv.Close)
	return d, srv, &active, switched
}

func post(t *testing.T, srv *httptest.Server, path, body string) (int, string) {
	t.Helper()
	resp, raw := doAuthed(t, http.MethodPost, srv.URL+path, body, "")
	return resp.StatusCode, raw
}

func TestSwitchBackUndoesAndHolds(t *testing.T) {
	d, srv, _, switched := switchBackServer(t)
	code, body := post(t, srv, "/v1/switch/back", `{}`)
	if code != http.StatusOK {
		t.Fatalf("switch back: %d %s", code, body)
	}
	if len(*switched) != 1 || (*switched)[0] != "a" {
		t.Fatalf("switched = %v, want a", *switched)
	}
	if d.hold == nil || d.hold.AccountID != "a" {
		t.Fatalf("going back must hold a, got %+v", d.hold)
	}
	if d.recent != nil {
		t.Fatalf("receipt must be spent")
	}
	// Spent: a second press refuses.
	if code, _ := post(t, srv, "/v1/switch/back", `{}`); code != http.StatusConflict {
		t.Fatalf("second switch back: %d, want 409", code)
	}
}

func TestSwitchBackRefusals(t *testing.T) {
	t.Run("expired", func(t *testing.T) {
		d, srv, _, switched := switchBackServer(t)
		d.recent.BackUntil = time.Now().Add(-time.Second)
		if code, _ := post(t, srv, "/v1/switch/back", `{}`); code != http.StatusConflict {
			t.Fatalf("expired: %d, want 409", code)
		}
		if len(*switched) != 0 {
			t.Fatalf("expired switch back still switched")
		}
	})
	t.Run("moved since", func(t *testing.T) {
		_, srv, active, switched := switchBackServer(t)
		*active = "a"
		if code, _ := post(t, srv, "/v1/switch/back", `{}`); code != http.StatusConflict {
			t.Fatalf("moved: %d, want 409", code)
		}
		if len(*switched) != 0 {
			t.Fatalf("switch back after the user moved still switched")
		}
	})
	t.Run("no switch to undo", func(t *testing.T) {
		d, srv, _, _ := switchBackServer(t)
		d.recent = nil
		if code, _ := post(t, srv, "/v1/switch/back", `{}`); code != http.StatusConflict {
			t.Fatalf("nothing to undo: %d, want 409", code)
		}
	})
}

func TestHoldEndpoint(t *testing.T) {
	d, srv, _, _ := switchBackServer(t)
	code, body := post(t, srv, "/v1/autopilot/hold", `{}`)
	if code != http.StatusOK {
		t.Fatalf("hold: %d %s", code, body)
	}
	var h Hold
	if err := json.Unmarshal([]byte(body), &h); err != nil || h.AccountID != "b" || !h.Until.After(time.Now()) {
		t.Fatalf("hold = %+v (%v)", h, err)
	}
	evs, _ := d.Store.Events(0)
	if len(evs) == 0 || evs[len(evs)-1].Kind != "held_by_you" {
		t.Fatalf("hold must leave a held_by_you event: %+v", evs)
	}
	resp, _ := doAuthed(t, http.MethodDelete, srv.URL+"/v1/autopilot/hold", "", "")
	if resp.StatusCode != http.StatusOK || d.hold != nil {
		t.Fatalf("clear hold: %d, hold %+v", resp.StatusCode, d.hold)
	}
	// Nobody active: nothing to hold.
	d.Active = func(context.Context) string { return "" }
	if code, _ := post(t, srv, "/v1/autopilot/hold", `{}`); code != http.StatusConflict {
		t.Fatalf("hold with no active account: %d, want 409", code)
	}
}

func TestPauseEndpoint(t *testing.T) {
	d, srv, _, _ := switchBackServer(t)
	for _, bad := range []string{
		`{}`,
		`{"minutes": -5}`,
		`{"until": "` + time.Now().Add(-time.Hour).UTC().Format(time.RFC3339) + `"}`,
		`{"until": "` + time.Now().Add(8*24*time.Hour).UTC().Format(time.RFC3339) + `"}`,
		`not json`,
	} {
		if code, _ := post(t, srv, "/v1/autopilot/pause", bad); code != http.StatusBadRequest {
			t.Errorf("pause %s: %d, want 400", bad, code)
		}
	}
	if code, body := post(t, srv, "/v1/autopilot/pause", `{"minutes": 60}`); code != http.StatusOK {
		t.Fatalf("pause: %d %s", code, body)
	}
	cfg, _ := d.Store.Config()
	if !cfg.Autopilot.Paused(time.Now()) {
		t.Fatalf("pause not saved: %+v", cfg.Autopilot)
	}
	if st, _ := d.State(context.Background()); st.Glance == nil || st.Glance.Autopilot != "paused" {
		t.Fatalf("glance must say paused: %+v", st.Glance)
	}
	resp, _ := doAuthed(t, http.MethodDelete, srv.URL+"/v1/autopilot/pause", "", "")
	cfg, _ = d.Store.Config()
	if resp.StatusCode != http.StatusOK || cfg.Autopilot.PausedUntil != nil {
		t.Fatalf("resume: %d %+v", resp.StatusCode, cfg.Autopilot)
	}
}

// A hold skips one switch: it ends when the user moves off the account and
// never outlives the 5-hour window (review P1).
func TestHoldEndsWhenYouMoveAndNeverOutlivesTheWindow(t *testing.T) {
	d, _, _ := pilotDaemon(t, nil)
	now := time.Now()
	d.hold = &Hold{AccountID: "a", Until: now.Add(3 * time.Hour)}
	if d.activeHold("b", now) != nil || d.hold != nil {
		t.Fatalf("moving to b must end a's hold: %+v", d.hold)
	}
	if d.activeHold("a", now) != nil {
		t.Fatal("coming back to a must not revive the hold")
	}
	// No open window: at most 5 hours.
	if got := d.holdUntil("a", now); got.Sub(now) > sessionLength {
		t.Errorf("hold until %v, more than one window", got)
	}
	// A weekly-only account can't stretch it to days.
	reset := now.Add(4 * 24 * time.Hour).UTC()
	if err := d.Store.SaveSnapshot(&store.UsageSnapshot{AccountID: "a", AsOf: now.UTC(),
		Buckets: []store.Bucket{{Kind: "weekly_all", Percent: 90, ResetsAt: &reset}}}); err != nil {
		t.Fatal(err)
	}
	if got := d.holdUntil("a", now); got.Sub(now) > sessionLength {
		t.Errorf("weekly-only hold until %v", got)
	}
	// An open window: until its reset.
	win := now.Add(90 * time.Minute).UTC()
	if err := d.Store.SaveSnapshot(&store.UsageSnapshot{AccountID: "a", AsOf: now.UTC(),
		Buckets: []store.Bucket{{Kind: "session", Percent: 80, ResetsAt: &win}}}); err != nil {
		t.Fatal(err)
	}
	if got := d.holdUntil("a", now); !got.Equal(win) {
		t.Errorf("hold until %v, want the window's reset %v", got, win)
	}
}

// A Settings save that doesn't carry the pause doesn't cancel it.
func TestConfigPutKeepsAPause(t *testing.T) {
	d, srv, _, _ := switchBackServer(t)
	until := time.Now().Add(time.Hour).UTC().Truncate(time.Second)
	if err := d.updateAutopilot(func(c *pilotapi.AutopilotConfig) { c.PausedUntil = &until }); err != nil {
		t.Fatal(err)
	}
	resp, body := doAuthed(t, http.MethodPut, srv.URL+"/v1/config", `{"autopilot":{"disabled":false},"notifications":{"disabled":true}}`, "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT config: %d %s", resp.StatusCode, body)
	}
	cfg, _ := d.Store.Config()
	if cfg.Autopilot.PausedUntil == nil || !cfg.Autopilot.PausedUntil.Equal(until) {
		t.Fatalf("a Settings save cancelled the pause: %+v", cfg.Autopilot)
	}
}

func TestSwitchBackOnlyUndoesTheSwitchItNames(t *testing.T) {
	_, srv, _, switched := switchBackServer(t)
	if code, _ := post(t, srv, "/v1/switch/back", `{"to":"someone-else"}`); code != http.StatusConflict {
		t.Fatalf("an older notification's Switch Back: %d, want 409", code)
	}
	if len(*switched) != 0 {
		t.Fatal("a stale Switch Back switched")
	}
	if code, body := post(t, srv, "/v1/switch/back", `{"to":"a"}`); code != http.StatusOK {
		t.Fatalf("the right one: %d %s", code, body)
	}
}

func TestSwitchBackRefusesAWatchedAccountBeforeSwitching(t *testing.T) {
	d, srv, _, switched := switchBackServer(t)
	d.Pinned = func(a store.Account) bool { return a.ID == "a" }
	if code, _ := post(t, srv, "/v1/switch/back", `{}`); code != http.StatusConflict {
		t.Fatalf("watched target: %d, want 409", code)
	}
	if len(*switched) != 0 {
		t.Fatal("switched to a watched account — and spent a refresh doing it")
	}
}
