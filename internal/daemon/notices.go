package daemon

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"time"
)

// Notice is the wire shape of one user-facing notification, delivered live
// over the authenticated GET /v1/notices SSE stream to the connected native
// app, which posts it through UNUserNotificationCenter. There are four
// kinds and nothing else (design v2): needs_you, stopped, switched and
// cant_act. The title is the fact — macOS already shows the app's name.
type Notice struct {
	ID    string    `json:"id"`
	At    time.Time `json:"at"`
	Kind  string    `json:"kind,omitempty"`
	Title string    `json:"title"`
	Body  string    `json:"body"`
	// AccountID threads an account's notices together in Notification
	// Center.
	AccountID string `json:"account_id,omitempty"`
	// Level is the interruption level: time_sensitive | active | passive.
	Level string `json:"level,omitempty"`
	Sound bool   `json:"sound,omitempty"`
	// Action is the one button, when there is a fix to offer.
	Action *NoticeAction `json:"action,omitempty"`
}

// NoticeAction is a notification's one button. ID is a machine verb the app
// maps to the same action the UI offers: switch | switch_back | sign_in |
// add_account | make_switchable.
type NoticeAction struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Target string `json:"target,omitempty"`
}

// noticeSeq disambiguates two notices dispatched within the same
// nanosecond. Ids are not secret — a process-wide counter is enough, no
// crypto/rand needed.
var noticeSeq atomic.Uint64

func newNoticeID() string {
	return fmt.Sprintf("%d-%d", time.Now().UnixNano(), noticeSeq.Add(1))
}

// noticeBus fans dispatched notices out to any connected /v1/notices SSE
// subscriber. Unlike broadcaster (events.go), it never coalesces to "latest
// wins": every dispatched notice is its own discrete user-facing event, so
// each subscriber gets a small buffered channel instead of a size-1 slot.
//
// Stateless by design: a notice dispatched while nobody is subscribed is
// never queued or replayed. The app only subscribes while it can deliver,
// so "nobody subscribed" means the app is closed or notifications are off —
// and then llmpilot stays silent. (It used to fall back to an osascript
// banner, which ignored the user's choice and showed up as coming from
// Script Editor.)
type noticeBus struct {
	mu   sync.Mutex
	subs map[chan Notice]struct{}
}

func newNoticeBus() *noticeBus {
	return &noticeBus{subs: map[chan Notice]struct{}{}}
}

func (b *noticeBus) subscribe() chan Notice {
	ch := make(chan Notice, 4)
	b.mu.Lock()
	b.subs[ch] = struct{}{}
	b.mu.Unlock()
	return ch
}

func (b *noticeBus) unsubscribe(ch chan Notice) {
	b.mu.Lock()
	delete(b.subs, ch)
	b.mu.Unlock()
	// Deliberately never closed (same discipline as broadcaster.unsubscribe):
	// a send from a dispatch that already snapshotted this channel (see
	// below) must never panic on a closed channel. Unreferenced after this
	// call, the channel is simply garbage.
}

// dispatch delivers n to every subscriber connected AT THIS INSTANT, or —
// only when there were none — runs fallback (nil in production: nothing).
// The subscriber snapshot is taken under the same lock subscribe/
// unsubscribe use, so the decision is atomic with respect to concurrent
// (un)subscribe calls; the sends happen after the lock is released.
//
// One narrow, accepted race remains: a subscriber that connects in the gap
// between the snapshot and the send misses this one notice. There is no
// replay buffer (stateless by design), so the NEXT notice is the first it
// sees.
func (b *noticeBus) dispatch(n Notice, fallback func()) {
	b.mu.Lock()
	subs := make([]chan Notice, 0, len(b.subs))
	for ch := range b.subs {
		subs = append(subs, ch)
	}
	b.mu.Unlock()

	if len(subs) == 0 {
		if fallback != nil {
			fallback()
		}
		return
	}
	for _, ch := range subs {
		select {
		case ch <- n:
		default:
			// This subscriber's buffer is full — notices are rare (threshold
			// crossings, autopilot events), so this only drops under a burst
			// a slow reader was never going to keep up with. Never block the
			// dispatcher over one stuck client.
		}
	}
}

// NoticeDispatcher is what Notify is wired to: deliver to /v1/notices
// subscribers, and — only when nobody was connected — hand the notice to
// fallback. Production passes nil (silence); the sandbox passes a logging
// stub so e2e runs can observe notices without a real banner.
func (d *Daemon) NoticeDispatcher(fallback func(ctx context.Context, n Notice)) func(ctx context.Context, n Notice) {
	return func(ctx context.Context, n Notice) {
		if n.ID == "" {
			n.ID = newNoticeID()
		}
		if n.At.IsZero() {
			n.At = time.Now()
		}
		var fb func()
		if fallback != nil {
			fb = func() { fallback(ctx, n) }
		}
		d.notices.dispatch(n, fb)
	}
}

// post sends one notice through Notify, or through the title/body
// NotifyUser seam tests use. Nil-safe.
func (d *Daemon) post(ctx context.Context, n Notice) {
	switch {
	case d.Notify != nil:
		d.Notify(ctx, n)
	case d.NotifyUser != nil:
		d.NotifyUser(ctx, n.Title, n.Body)
	}
}
