package statusline

import (
	"fmt"
	"time"
	"unicode/utf8"
)

// glanceMaxCols bounds the glance phrase: it sits in peripheral vision all
// day, so it has to read in a quarter of a second.
const glanceMaxCols = 40

// glanceStaleAfter is when a figure starts saying "as of".
const glanceStaleAfter = 5 * time.Minute

// renderGlance is the default line: the daemon's five-state answer in the
// same words as the menu bar — account, then what's happening, then what's
// next. It reads the daemon's cache copy (cache/glance.json), never the
// network, and stamps staleness itself so a quiet hour reads as "as of",
// never as live.
func renderGlance(ctx *Ctx, o segOpts) []Span {
	privacy := o.boolean("privacy", false) || ctx.Privacy
	if ctx.DaemonUp != nil && !ctx.DaemonUp() {
		return []Span{spanSem("llmpilot: not watching", SemDim)}
	}
	ctx.resolve()
	if ctx.acct == nil {
		if ctx.email != "" {
			return []Span{spanSem("unlisted account · add it in llmpilot", SemDim)}
		}
		return []Span{spanSem("llmpilot: no account", SemDim)}
	}
	var line, state string
	var asOf time.Time
	if ctx.Store != nil {
		if doc, err := ctx.Store.Glance(); err == nil && doc != nil {
			if e, ok := doc.Accounts[ctx.acct.ID]; ok {
				line, state, asOf = e.Line, e.State, e.AsOf
				if privacy {
					line = e.Private
				}
			}
		}
	}
	if line == "" {
		name := ctx.acct.Label
		if privacy {
			name = fmt.Sprintf("acct %d", ctx.idx)
		}
		return []Span{spanSem(name+" …", SemDim)}
	}
	sem := SemNone
	switch state {
	case "handoff":
		sem = SemAccent
	case "needs_you":
		sem = SemWarn
	case "stopped":
		sem = SemCrit
	case "not_watching":
		sem = SemDim
	}
	if !asOf.IsZero() && ctx.Now.Sub(asOf) > glanceStaleAfter {
		line = "~ " + line + " · as of " + agoShort(ctx.Now.Sub(asOf))
		sem = SemDim
	}
	return []Span{spanSem(clip(line, glanceMaxCols), sem)}
}

// agoShort is the status line's stale stamp: "4m", "2h", "3d".
func agoShort(d time.Duration) string {
	switch {
	case d < time.Hour:
		return fmt.Sprintf("%dm", max(1, int(d.Minutes())))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	default:
		return fmt.Sprintf("%dd", int(d.Hours()/24))
	}
}

// clip shortens s to n columns, ending in "…" when it had to cut.
func clip(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return string(r[:n-1]) + "…"
}
