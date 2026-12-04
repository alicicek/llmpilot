import SwiftUI

/// The top of Today (design v2): the same headline and Next line as the menu
/// bar, word for word, then who's ready. Every string is the daemon's.
struct TodayHeader: View {
    @ObservedObject var fleet: FleetViewModel
    let glance: Glance
    let accounts: [AccountState]

    var body: some View {
        HStack(alignment: .top, spacing: 28) {
            GlanceHero(glance: glance, figureSize: 34, action: heroAction,
                       limits: active?.lane?.limits ?? [],
                       email: active.flatMap { fleet.emailLine(for: $0) })
                .frame(maxWidth: 380, alignment: .leading)
            if let next = glance.next, !(glance.state == .handoff && next.action == "hold") {
                VStack(alignment: .leading, spacing: 6) {
                    Text("Next")
                        .font(.system(size: 11, weight: .medium))
                        .foregroundColor(CockpitTheme.sec)
                    GlanceNextLine(next: next, state: glance.state, busy: busy(next),
                                   prominent: glance.needsAction) {
                        Task { await fleet.perform(next) }
                    }
                }
                .frame(maxWidth: 320, alignment: .leading)
            }
            VStack(alignment: .leading, spacing: 6) {
                Text("Ready")
                    .font(.system(size: 11, weight: .medium))
                    .foregroundColor(CockpitTheme.sec)
                Text(readyLine)
                    .font(CockpitTheme.numeric(12))
                    .foregroundColor(CockpitTheme.text)
                    .fixedSize(horizontal: false, vertical: true)
            }
            Spacer(minLength: 0)
        }
        .padding(16)
        .background(CockpitTheme.panel, in: RoundedRectangle(cornerRadius: 10))
        .overlay(RoundedRectangle(cornerRadius: 10).stroke(CockpitTheme.hairSoft))
        .accessibilityIdentifier("today-header")
    }

    /// The account the glance is about.
    private var active: AccountState? { accounts.first { $0.id == glance.accountID } }

    /// "theo, ivy" — or when the first one is back: "None now · kai at 16:30".
    private var readyLine: String {
        let ready = accounts.filter { $0.lane?.ready == true }.map { fleet.displayName(for: $0) }
        if !ready.isEmpty { return ready.joined(separator: ", ") }
        if let at = glance.readyAt, let id = glance.readyNext,
           let name = accounts.first(where: { $0.id == id }).map({ fleet.displayName(for: $0) })
        {
            return "None now · \(name) at \(Format.clock(at))"
        }
        return accounts.count < 2 ? "Add a second account to switch" : "None now"
    }

    /// The handoff's Hold rides the verdict row, as in the popover.
    private var heroAction: GlanceHero.HeroAction? {
        guard glance.state == .handoff, let next = glance.next, next.action == "hold", let label = next.label else { return nil }
        return GlanceHero.HeroAction(label: label, busy: busy(next)) {
            Task { await fleet.perform(next) }
        }
    }

    private func busy(_ next: GlanceNext) -> Bool {
        next.action == "switch" ? fleet.switchingID != nil : fleet.autopilotBusy != nil
    }
}

/// Health, only when it matters (design v2): nothing when healthy; a
/// one-line banner with the fix button when a finding has one. The full
/// list opens from the toolbar's "N to fix" capsule.
struct HealthBanner: View {
    @ObservedObject var model: DoctorPanelModel

    var body: some View {
        if let finding = model.firstFixable {
            HStack(spacing: 12) {
                Text(finding.title)
                    .font(.system(size: 12))
                    .foregroundColor(CockpitTheme.text)
                    .fixedSize(horizontal: false, vertical: true)
                Spacer(minLength: 8)
                Button(model.remedyLabel(for: finding)) { model.run(model.remedyAction(for: finding)) }
                    .controlSize(.small)
                    .disabled(model.actionBusy)
            }
            .padding(.horizontal, 14)
            .padding(.vertical, 9)
            .background(CockpitTheme.warnBg, in: RoundedRectangle(cornerRadius: 8))
            .overlay(RoundedRectangle(cornerRadius: 8).stroke(CockpitTheme.warnBd, lineWidth: 1))
            .accessibilityIdentifier("health-banner")
        }
    }
}

/// The toolbar capsule: "1 to fix" — absent when there is nothing to fix.
struct HealthCapsule: View {
    @ObservedObject var model: DoctorPanelModel
    let reloadKey: String
    @State private var open = false

    var body: some View {
        if model.toFix > 0 {
            Button { open.toggle() } label: {
                Text("\(model.toFix) to fix")
                    .font(.system(size: 11.5, weight: .semibold))
                    .foregroundColor(CockpitTheme.warn)
                    .padding(.horizontal, 10)
                    .padding(.vertical, 4)
                    .background(Capsule().fill(CockpitTheme.warnBg))
                    .overlay(Capsule().stroke(CockpitTheme.warnBd, lineWidth: 1))
            }
            .buttonStyle(.plain)
            .accessibilityIdentifier("health-capsule")
            .popover(isPresented: $open, arrowEdge: .bottom) {
                ScrollView {
                    DoctorPanelView(model: model, reloadKey: reloadKey)
                        .padding(12)
                }
                .frame(width: 560)
                .frame(maxHeight: 520)
            }
        }
    }
}

/// Keeps the health sweep loading and fresh while no panel is on screen —
/// the sweep must run so a finding can surface the moment it exists.
struct HealthLoader: View {
    @ObservedObject var model: DoctorPanelModel
    let reloadKey: String

    var body: some View {
        Color.clear.frame(height: 0)
            .task(id: reloadKey) { await model.reloadIfKeyChanged(reloadKey) }
    }
}

/// Says so when the menu bar icon is hidden, with the fix one click away.
/// Checked when the cockpit appears and again every minute it stays open.
struct MenuBarHiddenBanner: View {
    let tick: Date
    @State private var hidden = false

    var body: some View {
        Group {
            if hidden {
                HStack(spacing: 12) {
                    Text("llmpilot's menu bar icon is hidden — behind the notch, or turned off in System Settings.")
                        .font(.system(size: 12))
                        .foregroundColor(CockpitTheme.text)
                        .fixedSize(horizontal: false, vertical: true)
                    Spacer(minLength: 8)
                    Button("Open Menu Bar Settings…") { NSWorkspace.shared.open(MenuBarPresence.settingsURL) }
                        .controlSize(.small)
                }
                .padding(.horizontal, 14)
                .padding(.vertical, 9)
                .background(CockpitTheme.panel, in: RoundedRectangle(cornerRadius: 8))
                .overlay(RoundedRectangle(cornerRadius: 8).stroke(CockpitTheme.hair, lineWidth: 1))
                .accessibilityIdentifier("menubar-hidden-banner")
            }
        }
        .task(id: tick) {
            // Hosted tests have no status item at all — never claim hidden there.
            guard ProcessInfo.processInfo.environment["XCTestConfigurationFilePath"] == nil else { return }
            hidden = MenuBarPresence.isHidden()
        }
    }
}

/// Said once, the first time there's a second account to switch between:
/// what llmpilot stores, and that Anthropic's terms don't say how they apply
/// (README "A note on Anthropic's terms"). Dismissed for good with Got It.
struct TermsNote: View {
    let accountCount: Int
    var defaults: UserDefaults = .standard
    @State private var seen = false

    static let key = "termsNoteSeen"
    static let readMore = URL(string: "https://github.com/alicicek/llmpilot#a-note-on-anthropics-terms")!
    static let copy =
        "To switch, llmpilot keeps a copy of each account's sign-in in this Mac's Keychain. " +
        "Anthropic's terms don't say how they apply to a tool like this — worth a read before you rely on it."

    var body: some View {
        Group {
            if accountCount >= 2, !seen {
                HStack(alignment: .top, spacing: 12) {
                    Text(Self.copy)
                        .font(.system(size: 12))
                        .foregroundColor(CockpitTheme.text)
                        .fixedSize(horizontal: false, vertical: true)
                    Spacer(minLength: 8)
                    Button("Read the Note") { NSWorkspace.shared.open(Self.readMore) }
                        .buttonStyle(.link)
                        .font(.system(size: 12))
                    Button("Got It") {
                        defaults.set(true, forKey: Self.key)
                        seen = true
                    }
                    .controlSize(.small)
                    .accessibilityIdentifier("terms-note-dismiss")
                }
                .padding(.horizontal, 14)
                .padding(.vertical, 9)
                .background(CockpitTheme.panel, in: RoundedRectangle(cornerRadius: 8))
                .overlay(RoundedRectangle(cornerRadius: 8).stroke(CockpitTheme.hair, lineWidth: 1))
                .accessibilityIdentifier("terms-note")
            }
        }
        .onAppear { seen = defaults.bool(forKey: Self.key) }
    }
}
