package statusline

import (
	"strings"
	"testing"
	"time"

	"github.com/alicicek/llmpilot/internal/store"
)

func glanceCtx(t *testing.T, tier Tier, e store.GlanceLineDoc) *Ctx {
	t.Helper()
	ctx := fixtureCtx(t, tier)
	ctx.DaemonUp = func() bool { return true }
	if err := ctx.Store.SaveGlance(store.GlanceDoc{
		Version: store.GlanceVersion, ActiveID: "acct-2", State: e.State,
		Accounts: map[string]store.GlanceLineDoc{"acct-2": e},
	}); err != nil {
		t.Fatal(err)
	}
	return ctx
}

func renderOne(ctx *Ctx, opts map[string]any) string {
	return Render(Config{Version: 1, Segments: []SegmentConfig{{ID: "glance", Options: opts}}}, ctx)
}

func TestGlanceSegmentSpeaksTheDaemonsWords(t *testing.T) {
	e := store.GlanceLineDoc{Line: "two → three ≈ 15:35", Private: "acct 2 → acct 3 ≈ 15:35", State: "handoff", AsOf: now.Add(-time.Minute)}
	if got := renderOne(glanceCtx(t, TierPlain, e), nil); got != e.Line {
		t.Errorf("got %q, want %q", got, e.Line)
	}
	if got := renderOne(glanceCtx(t, TierPlain, e), map[string]any{"privacy": true}); got != e.Private {
		t.Errorf("privacy: got %q, want %q", got, e.Private)
	}
	if got := renderOne(glanceCtx(t, Tier16, e), nil); got != "\x1b[36m"+e.Line+"\x1b[0m" {
		t.Errorf("handoff colour: %q", got)
	}
	needs := e
	needs.Line, needs.State = "two · wall ≈ 15:50 · three ready", "needs_you"
	if got := renderOne(glanceCtx(t, Tier16, needs), nil); !strings.HasPrefix(got, "\x1b[33m") {
		t.Errorf("needs you must be amber: %q", got)
	}
	calm := e
	calm.Line, calm.State = "two · 86% · resets 16:56", "covered"
	if got := renderOne(glanceCtx(t, Tier16, calm), nil); got != calm.Line {
		t.Errorf("covered has no colour: %q", got)
	}
}

func TestGlanceSegmentStampsStaleness(t *testing.T) {
	e := store.GlanceLineDoc{Line: "two · 86% · resets 16:56", State: "covered", AsOf: now.Add(-7 * time.Minute)}
	if got := renderOne(glanceCtx(t, TierPlain, e), nil); got != "~ two · 86% · resets 16:56 · as of 7m" {
		t.Errorf("got %q", got)
	}
}

func TestGlanceSegmentEdges(t *testing.T) {
	e := store.GlanceLineDoc{Line: "two · 86%", State: "covered", AsOf: now}
	ctx := glanceCtx(t, TierPlain, e)
	ctx.DaemonUp = func() bool { return false }
	if got := renderOne(ctx, nil); got != "llmpilot: not watching" {
		t.Errorf("daemon down: %q", got)
	}
	long := e
	long.Line = "averyverylonglabel → anotherverylonglabel ≈ 15:35"
	if got := renderOne(glanceCtx(t, TierPlain, long), nil); len([]rune(got)) != glanceMaxCols || !strings.HasSuffix(got, "…") {
		t.Errorf("over 40 columns must clip: %q (%d)", got, len([]rune(got)))
	}
	none := fixtureCtx(t, TierPlain)
	none.DaemonUp = func() bool { return true }
	if got := renderOne(none, nil); got != "two …" {
		t.Errorf("no glance written yet: %q", got)
	}
	unlisted := fixtureCtx(t, TierPlain)
	unlisted.DaemonUp = func() bool { return true }
	unlisted.Dir = fakeDir(t, "stranger@example.dev")
	if got := renderOne(unlisted, nil); got != "unlisted account · add it in llmpilot" {
		t.Errorf("unlisted: %q", got)
	}
}
