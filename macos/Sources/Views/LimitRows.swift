import SwiftUI

// One row per limit, the same on every surface: the active account's rows
// in the popover and the cockpit's Today header, and the smaller rows under
// each other account. Every word and figure is the daemon's (glance.go
// LaneLimit); these views only lay them out.

/// A limit on the account in use: its name and reset on one line, the share
/// used at the right, the bar underneath.
struct LimitRow: View {
    var limit: LaneLimit
    /// Amber when this is the limit that runs out before it resets.
    var tint: Color?

    var body: some View {
        VStack(alignment: .leading, spacing: 5) {
            HStack(alignment: .firstTextBaseline, spacing: 6) {
                Text(limit.name)
                    .font(.system(size: 13, weight: .semibold))
                if let resets = limit.resets, !resets.isEmpty {
                    Text(resets)
                        .font(.system(size: 12).monospacedDigit())
                        .foregroundStyle(.secondary)
                }
                Spacer(minLength: 6)
                Text(limit.figure)
                    .font(.system(size: 15, weight: .semibold).monospacedDigit())
                    .foregroundStyle(tint ?? .primary)
            }
            .lineLimit(1)
            UsageBar(used: limit.used, tint: tint, height: 6)
        }
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(LimitRow.spoken(limit))
        .accessibilityIdentifier("limit-\(limit.id)")
    }

    /// "Fable, 72% used, resets Tue 12:00" — or, for a limit that has
    /// reset since the last read, "Weekly, reset, since Wed 19:00".
    static func spoken(_ limit: LaneLimit) -> String {
        var s = "\(limit.name), \(limit.figure)" + (limit.figure.hasSuffix("%") ? " used" : "")
        if let resets = limit.resets, !resets.isEmpty { s += ", \(resets)" }
        return s
    }
}

/// A limit on an account that isn't in use: one line — name, bar, share
/// used. Its reset is the row's tooltip.
struct CompactLimitRow: View {
    var limit: LaneLimit
    /// The account's numbers are last-known: drawn drained, never as live.
    var drained = false
    /// Every row in a list shares this, so the bars line up.
    var nameWidth: CGFloat = 46

    var body: some View {
        HStack(spacing: 8) {
            Text(limit.name)
                .font(.system(size: 11))
                .foregroundStyle(.secondary)
                .lineLimit(1)
                .frame(width: nameWidth, alignment: .leading)
            UsageBar(used: limit.used,
                     tint: drained ? Theme.drained : Color(nsColor: .secondaryLabelColor),
                     height: 4)
            Text(limit.figure)
                .font(.system(size: 11).monospacedDigit())
                .foregroundStyle(drained ? .secondary : .primary)
                .lineLimit(1)
                .fixedSize()
                .frame(minWidth: 34, alignment: .trailing)
        }
        .help(LimitRow.spoken(limit))
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(LimitRow.spoken(limit))
    }
}

/// An account's name, editable in place. Return saves, Esc or clicking
/// away leaves it as it was. The text being typed lives with the caller, so
/// it survives the view being rebuilt mid-word.
struct AccountNameField: View {
    var name: String
    var font: Font
    @Binding var editing: Bool
    @Binding var draft: String
    var commit: (String) -> Void

    @FocusState private var focused: Bool

    /// The registry's own cap, counted its way: code points
    /// (internal/switcher MaxLabelLen).
    static let maxLength = 24

    static func clamped(_ s: String) -> String {
        s.unicodeScalars.count > maxLength
            ? String(String.UnicodeScalarView(s.unicodeScalars.prefix(maxLength))) : s
    }

    var body: some View {
        if editing {
            TextField("Name", text: $draft)
                .textFieldStyle(.plain)
                .font(font)
                .padding(.horizontal, 5)
                .padding(.vertical, 2)
                // A field you can see you're typing in: the system's text
                // background and the focus blue, like renaming in Finder.
                .background(RoundedRectangle(cornerRadius: 5).fill(Color(nsColor: .textBackgroundColor)))
                .overlay(RoundedRectangle(cornerRadius: 5).stroke(Theme.accent, lineWidth: 1.5))
                .padding(.leading, -5)
                .focused($focused)
                .onSubmit {
                    let name = draft
                    editing = false
                    commit(name)
                }
                .onExitCommand { editing = false }
                .onChange(of: draft) { _, new in
                    let kept = Self.clamped(new)
                    if kept != new { draft = kept }
                }
                .onChange(of: focused) { _, has in
                    if !has { editing = false }
                }
                .onAppear {
                    // A field can't take the focus in the pass that makes it.
                    DispatchQueue.main.async { focused = true }
                }
                .accessibilityIdentifier("account-name-field")
        } else {
            Text(name).font(font).lineLimit(1)
        }
    }
}

/// The small pencil beside a name: the visible way into renaming.
struct RenameButton: View {
    var action: () -> Void

    var body: some View {
        Button(action: action) {
            Image(systemName: "pencil")
                .font(.system(size: 10.5, weight: .medium))
                .foregroundStyle(.secondary)
        }
        .buttonStyle(.plain)
        .help("Rename")
        .accessibilityLabel("Rename")
    }
}
