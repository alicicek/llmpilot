import SwiftUI
import AppKit

/// The menu bar icon (design v2): one 16 pt ring drawn as a TEMPLATE image,
/// so macOS tints it for light, dark and Reduce Transparency. The arc is the
/// share of the binding limit left. Shape changes before colour does, so it
/// reads in greyscale too — and there is no mode picker, because the app
/// knows which state applies:
///
///   covered        the ring
///   handoff soon   the ring with a chevron inside
///   needs you      the ring + "40m" to the wall
///   stopped        the ring with "!" + when you're back
///   paused         pause bars inside the ring
///   not watching   the whole icon at 35%
///
/// Width stays at icon + ≤ 7 characters: macOS hides menu bar extras first
/// when space runs out.
struct MenuBarLabel: View {
    @ObservedObject var model: FleetViewModel

    var body: some View {
        let look = MenuBarLook(model: model)
        HStack(spacing: 3) {
            Image(nsImage: StatusIcon.image(look.glyph, remaining: look.remaining))
            if let text = look.text {
                Text(text)
                    .font(.system(size: 12, weight: .medium).monospacedDigit())
            }
        }
        .opacity(look.drained ? 0.35 : 1)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(look.spoken)
    }
}

/// What the icon shows, derived once from the daemon's glance — pure, so the
/// ladder is unit-testable without drawing.
struct MenuBarLook: Equatable {
    var glyph: StatusIcon.Glyph
    var remaining: Double
    var text: String?
    var drained: Bool
    var spoken: String

    @MainActor init(model: FleetViewModel) {
        self.init(glance: model.status == .live ? model.glance : nil, live: model.status == .live,
                  hasAccounts: !model.accounts.isEmpty)
    }

    init(glance: Glance?, live: Bool, hasAccounts: Bool) {
        guard live else {
            self = MenuBarLook(glyph: .ring, remaining: 1, text: nil, drained: true,
                               spoken: "llmpilot, not watching")
            return
        }
        guard let g = glance else {
            self = MenuBarLook(glyph: .ring, remaining: 1, text: nil, drained: !hasAccounts,
                               spoken: hasAccounts ? "llmpilot" : "llmpilot, no accounts yet")
            return
        }
        let r = min(max(g.icon.remaining, 0), 1)
        switch g.icon.glyph {
        case "handoff":
            self = MenuBarLook(glyph: .handoff, remaining: r, text: nil, drained: false, spoken: g.spoken)
        case "text" where g.state == .stopped:
            self = MenuBarLook(glyph: .stopped, remaining: 0, text: g.icon.text.map(Self.clip), drained: false,
                               spoken: g.spoken)
        case "text":
            self = MenuBarLook(glyph: .ring, remaining: r, text: g.icon.text.map(Self.clip), drained: false,
                               spoken: g.spoken)
        case "paused":
            self = MenuBarLook(glyph: .paused, remaining: r, text: nil, drained: false, spoken: g.spoken)
        case "drained":
            self = MenuBarLook(glyph: .ring, remaining: r, text: nil, drained: true, spoken: g.spoken)
        default:
            self = MenuBarLook(glyph: .ring, remaining: r, text: nil, drained: false, spoken: g.spoken)
        }
    }

    init(glyph: StatusIcon.Glyph, remaining: Double, text: String?, drained: Bool, spoken: String) {
        self.glyph = glyph
        self.remaining = remaining
        self.text = text
        self.drained = drained
        self.spoken = spoken
    }

    /// Never wider than 7 characters next to the icon.
    static func clip(_ s: String) -> String { String(s.prefix(7)) }
}

enum StatusIcon {
    enum Glyph: Equatable { case ring, handoff, stopped, paused }

    static let size = NSSize(width: 16, height: 16)

    /// A template image: black on clear, tinted by the menu bar itself.
    static func image(_ glyph: Glyph, remaining: Double) -> NSImage {
        let img = NSImage(size: size, flipped: false) { _ in
            let center = NSPoint(x: 8, y: 8)
            let radius: CGFloat = 6.25
            let track = NSBezierPath()
            track.appendArc(withCenter: center, radius: radius, startAngle: 0, endAngle: 360)
            track.lineWidth = 1.75
            NSColor.black.withAlphaComponent(0.3).setStroke()
            track.stroke()
            if remaining > 0.005 {
                // From 12 o'clock, clockwise: what's LEFT of the binding
                // limit, so a full ring is a fresh one.
                let arc = NSBezierPath()
                arc.appendArc(withCenter: center, radius: radius,
                              startAngle: 90, endAngle: 90 - CGFloat(remaining) * 360, clockwise: true)
                arc.lineWidth = 1.75
                arc.lineCapStyle = .round
                NSColor.black.setStroke()
                arc.stroke()
            }
            NSColor.black.setFill()
            NSColor.black.setStroke()
            switch glyph {
            case .ring:
                break
            case .handoff:
                let chevron = NSBezierPath()
                chevron.move(to: NSPoint(x: 6.75, y: 10.5))
                chevron.line(to: NSPoint(x: 9.5, y: 8))
                chevron.line(to: NSPoint(x: 6.75, y: 5.5))
                chevron.lineWidth = 1.6
                chevron.lineCapStyle = .round
                chevron.lineJoinStyle = .round
                chevron.stroke()
            case .stopped:
                NSBezierPath(roundedRect: NSRect(x: 7.2, y: 7.2, width: 1.6, height: 4.2), xRadius: 0.8, yRadius: 0.8).fill()
                NSBezierPath(ovalIn: NSRect(x: 7.15, y: 4.4, width: 1.7, height: 1.7)).fill()
            case .paused:
                NSBezierPath(roundedRect: NSRect(x: 5.9, y: 5.5, width: 1.5, height: 5), xRadius: 0.6, yRadius: 0.6).fill()
                NSBezierPath(roundedRect: NSRect(x: 8.6, y: 5.5, width: 1.5, height: 5), xRadius: 0.6, yRadius: 0.6).fill()
            }
            return true
        }
        img.isTemplate = true
        return img
    }
}
