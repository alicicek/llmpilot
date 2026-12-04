import SwiftUI

// The glance's shared pieces, used by the popover and the cockpit's Today
// header alike so the two read word for word the same. Every string comes
// from the daemon (internal/daemon/glance.go); these views only lay it out.
// Colour appears only where a human action would change the outcome.

/// A bullet meter: the bar is what's used, the tick is where this limit
/// lands at its reset at the current pace. Neutral by design — the
/// headline carries the colour, never a percentage.
struct BulletMeter: View {
    var used: Double
    var projected: Double?
    var drained = false
    var height: CGFloat = 5

    var body: some View {
        GeometryReader { geo in
            let w = geo.size.width
            let u = CGFloat(min(max(used, 0), 100)) / 100
            ZStack(alignment: .leading) {
                Capsule().fill(Color(nsColor: .quaternaryLabelColor))
                Capsule()
                    .fill(drained ? Color(nsColor: .tertiaryLabelColor) : Color(nsColor: .secondaryLabelColor))
                    .frame(width: max(u * w, used > 0 ? height : 0))
                if let projected, !drained, projected > used + 1 {
                    let p = CGFloat(min(projected, 100)) / 100
                    Rectangle()
                        .fill(Color.primary)
                        .frame(width: 1.5, height: height + 5)
                        .offset(x: min(p * w, w - 1.5))
                }
            }
        }
        .frame(height: height)
        .accessibilityElement()
        .accessibilityLabel(Self.spoken(used: used, projected: projected))
    }

    static func spoken(used: Double, projected: Double?) -> String {
        var s = "\(Int(used.rounded(.down))) percent used"
        if let projected, projected > used + 1 {
            s += ", about \(Int(projected.rounded())) percent by the reset at this pace"
        }
        return s
    }
}

/// The Next line: the one thing that happens next, with its one action.
struct GlanceNextLine: View {
    var next: GlanceNext
    var state: Glance.State
    var busy: Bool
    var prominent: Bool
    var perform: () -> Void

    var body: some View {
        if prominent, next.label != nil {
            // Needs you / stopped: the big action leads, the fact follows.
            VStack(alignment: .leading, spacing: 6) {
                actionButton.controlSize(.large)
                Text(next.text)
                    .font(.system(size: 11))
                    .foregroundStyle(.secondary)
                    .fixedSize(horizontal: false, vertical: true)
            }
        } else {
            HStack(alignment: .firstTextBaseline, spacing: 8) {
                Text(next.text)
                    .font(.system(size: 12).monospacedDigit())
                    // Handoff soon is the booked blue — the state's one
                    // coloured element.
                    .foregroundStyle(state == .handoff ? Theme.accent : .primary)
                    .fixedSize(horizontal: false, vertical: true)
                Spacer(minLength: 4)
                if next.label != nil {
                    actionButton.controlSize(.small)
                }
            }
        }
    }

    private var actionButton: some View {
        Button(action: perform) {
            Text(busy ? Self.busyLabel(next) : (next.label ?? ""))
                .frame(maxWidth: prominent ? .infinity : nil)
        }
        .disabled(busy)
        .accessibilityIdentifier("glance-action-\(next.action ?? "none")")
    }

    static func busyLabel(_ next: GlanceNext) -> String {
        switch next.action {
        case "hold": return "Holding…"
        case "release_hold": return "Undoing…"
        case "switch", "switch_back": return "Switching…"
        case "resume": return "Resuming…"
        default: return next.label ?? ""
        }
    }
}

/// A neutral avatar: the label's first letter on a quiet disc. Colour is for
/// meaning, and an account's name has none.
struct AvatarInitial: View {
    var label: String
    var size: CGFloat = 18

    var body: some View {
        Text(label.first.map { String($0).uppercased() } ?? "·")
            .font(.system(size: size * 0.5, weight: .semibold))
            .foregroundStyle(.secondary)
            .frame(width: size, height: size)
            .background(Circle().fill(Color(nsColor: .quaternaryLabelColor).opacity(0.6)))
            .accessibilityHidden(true)
    }
}
