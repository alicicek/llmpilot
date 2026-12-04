package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// GlanceDoc is the status line's copy of the daemon's answer, written to
// cache/glance.json so `llmpilot statusline` — which Claude Code runs on
// every refresh — reads one small file instead of asking the daemon. It
// holds account ids, labels, states and times; never a token or an email.
type GlanceDoc struct {
	Version   int                      `json:"version"`
	WrittenAt time.Time                `json:"written_at"`
	ActiveID  string                   `json:"active_id,omitempty"`
	State     string                   `json:"state,omitempty"`
	Accounts  map[string]GlanceLineDoc `json:"accounts"`
}

// GlanceLineDoc is one account's status line phrase, live (no "as of" —
// the status line stamps staleness itself, at render time).
type GlanceLineDoc struct {
	Line    string    `json:"line"`
	Private string    `json:"private"`
	State   string    `json:"state,omitempty"`
	AsOf    time.Time `json:"as_of"`
}

// GlanceVersion is the cache/glance.json schema.
const GlanceVersion = 1

func (s *Store) glancePath() string { return filepath.Join(s.home, "cache", "glance.json") }

// SaveGlance writes the status line's glance atomically.
func (s *Store) SaveGlance(doc GlanceDoc) error { return WriteJSONAtomic(s.glancePath(), doc) }

// Glance reads the status line's glance; nil when none was written yet.
func (s *Store) Glance() (*GlanceDoc, error) {
	data, err := os.ReadFile(s.glancePath())
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var doc GlanceDoc
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("parse %s: %w", s.glancePath(), err)
	}
	return &doc, nil
}
