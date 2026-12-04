import Foundation

// Mirror of the daemon's five-state answer (internal/daemon/glance.go).
// Every glance surface — menu bar icon, popover, cockpit headline — reads
// these strings as written: the daemon words them once, so the surfaces can
// never disagree. Field names are the Go JSON tags, spelled out.

/// The one answer: covered | handoff | needs_you | stopped | not_watching.
struct Glance: Decodable, Equatable {
    enum State: String, Decodable {
        case covered, handoff
        case needsYou = "needs_you"
        case stopped
        case notWatching = "not_watching"
        case unknown

        init(from decoder: Decoder) throws {
            self = State(rawValue: try decoder.singleValueContainer().decode(String.self)) ?? .unknown
        }
    }

    var state: State
    var reason: String?
    var accountID: String?
    var label: String?
    var plan: String?
    var headline: String
    var detail: String?
    var next: GlanceNext?
    var line: String
    var spoken: String
    var icon: GlanceIcon
    var binding: GlanceLimit?
    /// on | off | paused | free (unlicensed) | unavailable (no engine)
    var autopilot: String
    var pausedUntil: Date?
    var coveredUntil: Date?
    var wallAt: Date?
    var backAt: Date?
    var switchPlan: PlannedSwitch?
    var would: PlannedSwitch?
    var ready: String?
    var readyAt: Date?
    var readyNext: String?
    var hold: GlanceHold?
    var recent: SwitchReceipt?
    /// No 5-hour window is open: there is nothing of this window to meter.
    var fresh: Bool?
    /// The popover's picture: how much is left, the headline's tone, and
    /// when that limit resets. Absent while not watching.
    var gauge: GlanceGauge?
    var asOf: Date

    enum CodingKeys: String, CodingKey {
        case state, reason, label, plan, headline, detail, next, line, spoken, icon, binding, autopilot, would, ready, hold, recent, fresh, gauge
        case accountID = "account_id"
        case pausedUntil = "paused_until"
        case coveredUntil = "covered_until"
        case wallAt = "wall_at"
        case backAt = "back_at"
        case switchPlan = "switch"
        case readyAt = "ready_at"
        case readyNext = "ready_next"
        case asOf = "as_of"
    }

    /// Only these states may carry colour: a human action would change the
    /// outcome (design v2 — calm is grey).
    var needsAction: Bool { state == .needsYou || state == .stopped }
}

/// The popover's picture (design v3, owner pick "B"). left: share of the
/// limit still unused (0–100); of: that limit in words ("left this week");
/// tone: ok | warn | info | nil (no verdict yet); resets: "Resets Wed 19:00
/// · in 1 day 5 h".
struct GlanceGauge: Decodable, Equatable {
    var left: Double
    var of: String
    var tone: String?
    var resets: String?
    /// The figures' age once they're a few minutes old ("as of 8 min ago").
    var stamp: String?
    /// The limit this gauge is about, so the limit rows can mark it.
    var kind: String?
    var scope: String?

    /// Whether `limit` is the one the verdict speaks of.
    func isAbout(_ limit: LaneLimit) -> Bool {
        kind == limit.kind && (scope ?? "") == (limit.scope ?? "")
    }
}

/// One of an account's limits as a row draws it (glance.go LaneLimit):
/// name ("5-hour", "Weekly", "Fable"), share used (0–100), the same in
/// words ("72%"), and when it comes back ("resets Tue 12:00"), that it
/// already did ("reset Wed 19:00"), or "not started".
struct LaneLimit: Decodable, Equatable, Identifiable {
    var kind: String
    var scope: String?
    var name: String
    var used: Double
    var figure: String
    var resets: String?

    var id: String { kind + "|" + (scope ?? "") }
}

/// The Next line and its one action. action: hold | switch | switch_back |
/// resume | add_account (nil: information only).
struct GlanceNext: Decodable, Equatable {
    var text: String
    var action: String?
    var label: String?
    var target: String?
}

/// The menu bar template image. glyph: ring | handoff | text | paused |
/// drained. remaining: the binding limit's share left (0–1).
struct GlanceIcon: Decodable, Equatable {
    var glyph: String
    var remaining: Double
    var text: String?
}

/// One limit as the glance speaks of it. projected: where it lands at its
/// reset at this pace — the bullet meter's tick.
struct GlanceLimit: Decodable, Equatable {
    var kind: String
    var scope: String?
    var name: String
    var percent: Double
    var resetsAt: Date?
    var projected: Double?
    var wallAt: Date?

    enum CodingKeys: String, CodingKey {
        case kind, scope, name, percent, projected
        case resetsAt = "resets_at"
        case wallAt = "wall_at"
    }
}

struct PlannedSwitch: Decodable, Equatable {
    var from: String
    var to: String
    var at: Date
}

struct GlanceHold: Decodable, Equatable {
    var accountID: String
    var until: Date

    enum CodingKeys: String, CodingKey {
        case until
        case accountID = "account_id"
    }
}

struct SwitchReceipt: Decodable, Equatable {
    var from: String
    var to: String
    var at: Date
    var why: String
    var backUntil: Date

    enum CodingKeys: String, CodingKey {
        case from, to, at, why
        case backUntil = "back_until"
    }
}

/// One account's status word, the same on every surface. status: now |
/// ready | fresh | resting | low | open | stale | signed_out.
struct Lane: Decodable, Equatable {
    var status: String
    var word: String
    var figure: String?
    var ready: Bool
    var watched: Bool?
    var binding: GlanceLimit?
    var until: Date?
    /// Every limit the account has, in Anthropic's order (nil from a daemon
    /// too old to list them).
    var limits: [LaneLimit]?
}

extension Glance {
    /// The same answer with account names swapped for privacy names
    /// ("Account 2"), for screen sharing. Whole words only, so a name never
    /// rewrites part of another word.
    func redacting(_ names: [String: String]) -> Glance {
        guard !names.isEmpty else { return self }
        func swap(_ s: String) -> String {
            var out = s
            for (name, alias) in names where !name.isEmpty {
                let pattern = "(?<![\\p{L}\\p{N}_@.])" + NSRegularExpression.escapedPattern(for: name) + "(?![\\p{L}\\p{N}_])"
                if let re = try? NSRegularExpression(pattern: pattern) {
                    out = re.stringByReplacingMatches(in: out, range: NSRange(out.startIndex..., in: out),
                                                      withTemplate: NSRegularExpression.escapedTemplate(for: alias))
                }
            }
            return out
        }
        var g = self
        g.label = label.map(swap)
        g.headline = swap(headline)
        g.detail = detail.map(swap)
        g.line = swap(line)
        g.spoken = swap(spoken)
        if var n = next {
            n.text = swap(n.text)
            n.label = n.label.map(swap)
            g.next = n
        }
        return g
    }
}
