import SwiftUI

// Phase 2 chunk A: the native cockpit toolbar row + its error flash.
// Native port of web/src/shell/Toolbar.tsx (app name, daemon pill, add
// account, settings) and web/src/App.tsx's transient flash (App.tsx:
// 429-439). Wired into NativeCockpitRootView (NativeCockpitWindow.swift),
// which binds FlashBanner's dismiss to clearing FleetViewModel.lastError so
// a repeated identical error still re-surfaces.

// MARK: - error flash (App.tsx:206-212, 429-439)

/// Pure dismiss-state predicate for the toolbar's error flash: a message is
/// visible unless it exactly matches the last-dismissed one. A FRESH error
/// (even one that repeats earlier text after a dismiss+retry) must still
/// surface — which is why dismissal clears the SOURCE
/// (FleetViewModel.lastError = nil, the setFlash(null) twin) instead of
/// remembering dismissed text locally: a local memory would swallow a
/// repeated identical error forever.

/// One dismissible warn strip — native port of App.tsx's flash banner
/// (App.tsx:429-439): the daemon's error text (e.g. the 409-pinned copy from
/// internal/daemon/server.go handleSwitch) shown verbatim, manual dismiss
/// only. The web has no auto-dismiss timer, so neither does this.
struct FlashBanner: View {
    let message: String
    let onDismiss: () -> Void

    var body: some View {
        HStack(alignment: .top, spacing: 12) {
            Text(message)
                .font(.system(size: 11.5))
                .foregroundColor(CockpitTheme.warn)
                .fixedSize(horizontal: false, vertical: true)
            Spacer(minLength: 8)
            Button(action: onDismiss) {
                Text("✕").font(.system(size: 11.5, weight: .semibold))
            }
            .buttonStyle(.plain)
            .foregroundColor(CockpitTheme.warn)
            .accessibilityLabel("Dismiss")
        }
        .padding(.horizontal, 16)
        .padding(.vertical, 6)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(CockpitTheme.warnBg)
        .overlay(Rectangle().fill(CockpitTheme.warnBd).frame(height: 1), alignment: .bottom)
        .accessibilityElement(children: .combine)
    }
}

// MARK: - toolbar row (Toolbar.tsx)

/// Native port of the toolbar chrome: app name + ConnectivityPill (currently
/// inlined in NativeCockpitWindow.swift's `content(_:)`, lines 58-68) plus
/// Toolbar.tsx's add-account button (Toolbar.tsx:43-53) and settings gear
/// (Toolbar.tsx:95-101). Deliberately excludes Toolbar.tsx's "＋ Fresh
/// window" dropdown — deferred to Phase 3 with the scheduling system.
/// Add/settings are injected closures; this view wires no dialogs itself.
///
/// Header order per audit F15 (2026-08-16, owner decision: drop the healthy
/// pill; ? first, then ⚙, both left of Add account): [llmpilot] … [pill, only when not
/// live] [?] [⚙] [＋ Add account]; "＋ Fresh window" is passed in by the
/// caller (NativeCockpitWindow.swift) as `accessory`, still last.
struct NativeToolbarRow: View {
    let status: FleetViewModel.Status
    let asOfAge: String?
    /// Today | Week (CockpitViewKind raw values); nil hides the switch.
    var view: Binding<String>? = nil
    /// The "N to fix" capsule — renders nothing when healthy.
    var health: AnyView? = nil
    let onAddAccount: () -> Void
    let onSettings: () -> Void
    /// Toolbar.tsx:16 — replays the guided tour; nil hides the control
    /// (App.tsx:426's `canGuide ? () => setTourOpen(true) : undefined` —
    /// "nothing to point at").
    var onGuide: (() -> Void)? = nil
    /// Last control on the row (the cockpit's "＋ Fresh window" menu). It
    /// lives inside the row so the view switch centers on the full width.
    var accessory: AnyView? = nil

    var body: some View {
        CenteredMiddleLayout(spacing: 10) {
            // The window is titled by its view.
            Text(CockpitViewKind(rawValue: view?.wrappedValue ?? "")?.title ?? "Today")
                .font(.system(size: 15, weight: .semibold))
                .accessibilityAddTraits(.isHeader)
            if let view {
                Picker("View", selection: view) {
                    ForEach(CockpitViewKind.allCases, id: \.rawValue) { Text($0.segment).tag($0.rawValue) }
                }
                .pickerStyle(.segmented)
                .labelsHidden()
                .frame(width: 150)
                .accessibilityIdentifier("cockpit-view-switch")
            }
            HStack(spacing: 10) {
                if let health { health }
                // F15: the permanently-green "Daemon active" pill is gone —
                // this slot now shows only the non-healthy states (connecting/
                // starting/down); nothing renders while the daemon is live.
                if status != .live {
                    ConnectivityPill(status: status, asOfAge: asOfAge)
                }
                if let onGuide {
                    guideButton(onGuide)
                }
                settingsButton
                addAccountButton
                if let accessory { accessory }
            }
        }
    }

    /// Toolbar.tsx:85-94 "Show me around" — a plain "?" affordance next to
    /// the settings gear.
    private func guideButton(_ action: @escaping () -> Void) -> some View {
        Button(action: action) {
            Text("?")
                .font(.system(size: 13, weight: .semibold))
                .foregroundColor(CockpitTheme.sec)
        }
        .buttonStyle(.plain)
        .accessibilityLabel("Show me around")
        .accessibilityIdentifier("tour-show-me-around")
    }

    private var addAccountButton: some View {
        Button(action: onAddAccount) {
            HStack(spacing: 6) {
                Text("Add Account…")
                    .font(.system(size: 11.5))
                    .foregroundColor(CockpitTheme.sec)
            }
            .padding(.horizontal, 12)
            .padding(.vertical, 6)
            .overlay(RoundedRectangle(cornerRadius: 6).stroke(CockpitTheme.hair, lineWidth: 1))
        }
        .buttonStyle(.plain)
        .accessibilityIdentifier("cockpit-add-account")
    }

    private var settingsButton: some View {
        Button(action: onSettings) {
            Image(systemName: "gearshape")
                .font(.system(size: 13))
                .foregroundColor(CockpitTheme.sec)
        }
        .buttonStyle(.plain)
        .accessibilityLabel("Settings")
        // The real-click gate (scripts/e2e-real-click.sh) locates the gear
        // by identifier: SwiftUI exposes no AXDescription for an
        // image-only plain button, so the label alone is not addressable
        // from System Events.
        .accessibilityIdentifier("cockpit-settings")
    }
}

/// Leading view at the leading edge, trailing view at the trailing edge, and
/// an optional middle view centered on the whole row. Unlike two Spacers,
/// the middle holds still when the title or the controls change width (the
/// Today/This Week title, the health capsule appearing). A row too narrow to
/// center it slides the middle toward the free side rather than overlap.
/// Subviews: [leading, trailing] or [leading, middle, trailing].
struct CenteredMiddleLayout: Layout {
    var spacing: CGFloat = 10

    func sizeThatFits(proposal: ProposedViewSize, subviews: Subviews, cache: inout ()) -> CGSize {
        let sizes = subviews.map { $0.sizeThatFits(.unspecified) }
        let natural = sizes.reduce(0) { $0 + $1.width } + spacing * CGFloat(max(sizes.count - 1, 0))
        let width = proposal.width.flatMap { $0.isFinite ? $0 : nil } ?? natural
        return CGSize(width: width, height: sizes.map(\.height).max() ?? 0)
    }

    func placeSubviews(in bounds: CGRect, proposal: ProposedViewSize, subviews: Subviews, cache: inout ()) {
        guard let leading = subviews.first, let trailing = subviews.last, subviews.count >= 2 else {
            subviews.first?.place(at: CGPoint(x: bounds.minX, y: bounds.midY), anchor: .leading, proposal: .unspecified)
            return
        }
        let leadSize = leading.sizeThatFits(.unspecified)
        let trailSize = trailing.sizeThatFits(.unspecified)
        leading.place(at: CGPoint(x: bounds.minX, y: bounds.midY), anchor: .leading, proposal: ProposedViewSize(leadSize))
        trailing.place(at: CGPoint(x: bounds.maxX, y: bounds.midY), anchor: .trailing, proposal: ProposedViewSize(trailSize))
        guard subviews.count == 3 else { return }
        let middle = subviews[1]
        let midSize = middle.sizeThatFits(.unspecified)
        let x = Self.middleX(minX: bounds.minX, maxX: bounds.maxX, lead: leadSize.width,
                             middle: midSize.width, trail: trailSize.width, spacing: spacing)
        middle.place(at: CGPoint(x: x, y: bounds.midY), anchor: .leading, proposal: ProposedViewSize(midSize))
    }

    /// The middle view's leading x: the row's center, clamped between the
    /// two side views; when both clamps bite, it sits right after the
    /// leading view.
    static func middleX(minX: CGFloat, maxX: CGFloat, lead: CGFloat, middle: CGFloat, trail: CGFloat, spacing: CGFloat) -> CGFloat {
        let lo = minX + lead + spacing
        let hi = maxX - trail - spacing - middle
        return max(lo, min((minX + maxX) / 2 - middle / 2, hi))
    }
}

// MARK: - previews

#Preview("Toolbar row") {
    NativeToolbarRow(
        status: .live, asOfAge: nil,
        onAddAccount: {}, onSettings: {})
        .padding()
        .frame(width: 640)
}

#Preview("Toolbar row — down") {
    NativeToolbarRow(
        status: .down, asOfAge: "9 min ago",
        onAddAccount: {}, onSettings: {})
        .padding()
        .frame(width: 640)
}

#Preview("Flash banner") {
    FlashBanner(
        message: "mira signs in from its own folder (~/.claude-mira), so llmpilot watches it instead of switching to it",
        onDismiss: {})
        .frame(width: 640)
}
