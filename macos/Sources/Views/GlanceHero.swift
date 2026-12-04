import SwiftUI

// The popover's top (design v3, owner pick "B", 2026-11-03): how much is
// left in one big number, a usage bar that reads like every usage bar (full
// means used up), then two plain lines — the verdict with a real time
// ("Runs out tonight ≈ 20:30") and when the limit resets ("Resets Wed 19:00
// · in 1 day 5 h"). Every word is the daemon's (internal/daemon/glance.go);
// this file only draws them.

/// The verdict's colour. Colour carries meaning only: it lasts (green), it
/// runs out early or you're out (amber), a switch is booked (blue).
func gaugeTint(_ tone: String?) -> Color? {
    switch tone {
    case "ok": return Theme.ok
    case "warn": return Theme.warn
    case "info": return Theme.accent
    default: return nil
    }
}

struct GlanceHero: View {
    var glance: Glance
    /// Big-number size: the popover's 40, a touch smaller in the cockpit.
    /// Only the single-gauge fallback draws it.
    var figureSize: CGFloat = 40
    /// An action that rides the verdict row (the handoff's Hold).
    var action: HeroAction?
    /// Every limit of the account in use, one row each. Empty from a
    /// daemon too old to list them: the single gauge stands in.
    var limits: [LaneLimit] = []
    /// The account's email, under its name (nil: hidden, or it is the name).
    var email: String?
    /// Lets the name be edited in place (nil: it's plain text).
    var rename: Rename?

    struct HeroAction {
        var label: String
        var busy: Bool
        var perform: () -> Void
    }

    struct Rename {
        var editing: Binding<Bool>
        var draft: Binding<String>
        var begin: () -> Void
        var commit: (String) -> Void
    }

    @State private var headerHovered = false

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            header
            if let gauge = glance.gauge, !limits.isEmpty {
                verdictRow(tone: gauge.tone)
                    .padding(.top, 12)
                VStack(spacing: 11) {
                    // By position: two limits Anthropic hasn't named apart
                    // would share an id.
                    ForEach(Array(limits.enumerated()), id: \.offset) { _, limit in
                        LimitRow(limit: limit,
                                 tint: gauge.tone == "warn" && gauge.isAbout(limit) ? Theme.warn : nil)
                    }
                }
                .padding(.top, 14)
            } else if let gauge = glance.gauge {
                HStack(alignment: .firstTextBaseline, spacing: 6) {
                    Text(Self.percent(gauge.left))
                        .font(.system(size: figureSize, weight: .bold).monospacedDigit())
                        .accessibilityIdentifier("glance-left")
                    Text(gauge.of)
                        .font(.system(size: 15))
                        .foregroundStyle(.secondary)
                }
                .padding(.top, 10)
                UsageBar(used: 100 - gauge.left, tint: gauge.tone == "warn" ? Theme.warn : nil)
                    .padding(.top, 12)
                verdictRow(tone: gauge.tone)
                    .padding(.top, 10)
                if let resets = gauge.resets, !resets.isEmpty {
                    Text(resets)
                        .font(.system(size: 13).monospacedDigit())
                        .foregroundStyle(.secondary)
                        .padding(.top, 2)
                        .accessibilityIdentifier("glance-resets")
                }
            } else {
                // Not watching: no live figure to stand on — the headline
                // alone, drained grey, and the daemon's one line of why.
                Text(glance.headline)
                    .font(.system(size: 24, weight: .semibold))
                    .foregroundStyle(.secondary)
                    .padding(.top, 8)
                    .accessibilityIdentifier("glance-headline")
                if let detail = glance.detail, !detail.isEmpty {
                    Text(detail)
                        .font(.system(size: 12))
                        .foregroundStyle(.secondary)
                        .fixedSize(horizontal: false, vertical: true)
                        .padding(.top, 4)
                }
            }
        }
        .accessibilityElement(children: .contain)
    }

    /// Who you're on: the name (and plan), the email under it, and — once
    /// the figures are a few minutes old — their age at the right.
    @ViewBuilder private var header: some View {
        if let label = glance.label {
            VStack(alignment: .leading, spacing: 1) {
                HStack(alignment: .firstTextBaseline, spacing: 5) {
                    if let rename {
                        AccountNameField(name: label, font: .system(size: 13, weight: .semibold),
                                         editing: rename.editing, draft: rename.draft, commit: rename.commit)
                    } else {
                        Text(label).font(.system(size: 13, weight: .semibold)).lineLimit(1)
                    }
                    if rename?.editing.wrappedValue != true {
                        if let plan = glance.plan, !plan.isEmpty {
                            Text("· " + plan).font(.system(size: 13)).foregroundStyle(.secondary)
                        }
                        if let rename, headerHovered {
                            RenameButton(action: rename.begin)
                        }
                    }
                    Spacer(minLength: 6)
                    if !limits.isEmpty, let stamp = glance.gauge?.stamp, !stamp.isEmpty {
                        Text(stamp)
                            .font(.system(size: 11.5).monospacedDigit())
                            .foregroundStyle(.secondary)
                            .accessibilityIdentifier("glance-stamp")
                    }
                }
                if let email {
                    Text(email)
                        .font(.system(size: 11.5))
                        .foregroundStyle(.secondary)
                        .lineLimit(1)
                        .truncationMode(.middle)
                }
            }
            .contentShape(Rectangle())
            .onHover { headerHovered = $0 }
        }
    }

    @ViewBuilder private func verdictRow(tone: String?) -> some View {
        HStack(spacing: 8) {
            verdict(tone: tone)
            if let action {
                Spacer(minLength: 4)
                Button(action: action.perform) {
                    Text(action.busy ? "Holding…" : action.label)
                }
                .controlSize(.small)
                .disabled(action.busy)
                .accessibilityIdentifier("glance-action-hold")
            }
        }
    }

    @ViewBuilder private func verdict(tone: String?) -> some View {
        HStack(spacing: 5) {
            if tone == "ok" {
                Image(systemName: "checkmark").font(.system(size: 13, weight: .bold))
            }
            Text(glance.headline)
                .font(.system(size: 15, weight: .semibold).monospacedDigit())
                .lineLimit(1)
                .minimumScaleFactor(0.8)
        }
        .foregroundStyle(gaugeTint(tone) ?? .secondary)
        .accessibilityElement(children: .combine)
        .accessibilityIdentifier("glance-headline")
    }

    /// Whole percent, rounded down: never promise a point that isn't there.
    static func percent(_ left: Double) -> String {
        "\(Int(max(0, min(100, left)).rounded(.down)))%"
    }
}

/// A usage bar like every usage bar: the fill is what's used. Amber when
/// the limit runs out before it resets; otherwise the quiet primary.
struct UsageBar: View {
    var used: Double
    var tint: Color?
    var height: CGFloat = 10

    var body: some View {
        GeometryReader { geo in
            let u = CGFloat(min(max(used, 0), 100)) / 100
            ZStack(alignment: .leading) {
                Capsule().fill(Color(nsColor: .quaternaryLabelColor))
                Capsule()
                    .fill(tint ?? Color.primary.opacity(0.85))
                    .frame(width: used > 0 ? max(u * geo.size.width, height) : 0)
            }
        }
        .frame(height: height)
        .accessibilityElement()
        .accessibilityLabel("\(Int(min(max(used, 0), 100).rounded())) percent used")
        .accessibilityIdentifier("glance-usage-bar")
    }
}

/// The money row: what your use is worth at API prices — today, the last
/// 7 days, and those 7 days against what your plans cost.
struct SpendRow: View {
    /// What the use is worth; nil when the logs couldn't be read.
    var figures: SpendModel.Figures?
    /// Usage credits that are on: money Claude spends past the plan. Shown
    /// whether or not the worth figures loaded — it's real money.
    var credits: CreditSpend? = nil

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            if figures != nil {
                Text("Worth at API prices")
                    .font(.system(size: 11.5))
                    .foregroundStyle(.secondary)
            }
            HStack(alignment: .top, spacing: 8) {
                if let figures {
                    tile("Today", SpendModel.dollars(figures.today), nil)
                    tile("7 days", SpendModel.dollars(figures.week), SpendModel.multipleLine(figures))
                }
                if let credits {
                    tile("Extra usage", credits.formatted, "this month")
                        .help("Usage credits are on: past a plan limit, Claude keeps going and charges for it.")
                        .accessibilityIdentifier("spend-extra")
                }
            }
        }
        .help("What this use would cost on Anthropic's API, from your Claude Code logs. Your plan's price is fixed; this is the value you get from it.")
        .accessibilityElement(children: .combine)
        .accessibilityIdentifier("spend-row")
    }

    private func tile(_ k: String, _ v: String, _ note: String?) -> some View {
        VStack(alignment: .leading, spacing: 1) {
            Text(k).font(.system(size: 11.5)).foregroundStyle(.secondary)
            Text(v).font(.system(size: 17, weight: .semibold).monospacedDigit())
            if let note {
                Text(note).font(.system(size: 11.5).monospacedDigit()).foregroundStyle(.secondary)
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }
}
