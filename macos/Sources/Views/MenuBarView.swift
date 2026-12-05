import SwiftUI

/// The popover (design v2). It answers "what next?" in one line and offers
/// one action: the answer block, the Next line, up to four other accounts in
/// the user's own order, and the footer. It opens from cache — every fact
/// here came from the daemon's last pushed state — and drives like a menu
/// from the keyboard. Thin client: no figure is computed here.
struct MenuBarView: View {
    @ObservedObject var model: FleetViewModel
    /// The money row's figures (today, 7 days, × your plan).
    @ObservedObject var spend: SpendModel
    // Closes the popover after an action opens a window — otherwise it
    // lingers over the cockpit it just launched.
    @Environment(\.dismiss) private var dismiss
    var checkForUpdates: () -> Void = {}

    /// The highlighted account row (↑ ↓), nil until the keyboard moves.
    @State private var highlighted: String?
    @State private var hovered: String?
    /// Failed starts this popover has seen — three, and it stops pretending a
    /// retry will fix it.
    @State private var startTries = 0
    @AppStorage("glanceOfferShown") private var offerShown = false
    @State private var offerVisible = false
    /// Keyboard focus lands on the popover itself, so ↑ ↓ ↵ H Esc work the
    /// moment it opens (review: a focusable view without focus hears nothing).
    @FocusState private var keyboardFocus: Bool
    /// The account whose name is being edited in place, if any, and the
    /// text typed so far.
    @State private var renaming: String?
    @State private var renameDraft = ""
    /// The list's own height, as last laid out (nil before the first layout).
    @State private var listHeight: CGFloat?

    static let maxRows = 4

    /// `pointed` and `renaming` start a row under the pointer or in its
    /// name editor — states a render test can't reach with a real mouse.
    init(model: FleetViewModel, spend: SpendModel, checkForUpdates: @escaping () -> Void = {},
         pointed: String? = nil, renaming: String? = nil)
    {
        self.model = model
        self.spend = spend
        self.checkForUpdates = checkForUpdates
        _hovered = State(initialValue: pointed)
        _renaming = State(initialValue: renaming)
        _renameDraft = State(initialValue: model.accounts.first { $0.id == renaming }?.label ?? "")
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            list
            if let err = model.lastError, model.status == .live {
                Text(err)
                    .font(.system(size: 11))
                    .foregroundStyle(Theme.crit)
                    .fixedSize(horizontal: false, vertical: true)
                    .padding(.horizontal, 14)
                    .padding(.bottom, 8)
                    .accessibilityIdentifier("error-line")
            }
            Divider()
            footer
        }
        .frame(width: 340)
        .focusable()
        .focused($keyboardFocus)
        .focusEffectDisabled()
        .defaultFocus($keyboardFocus, true)
        // While a name is being typed, every key belongs to the field.
        .onKeyPress(.upArrow) { guard renaming == nil else { return .ignored }; move(-1); return .handled }
        .onKeyPress(.downArrow) { guard renaming == nil else { return .ignored }; move(1); return .handled }
        .onKeyPress(.return) { renaming == nil ? switchHighlighted() : .ignored }
        .onKeyPress(.escape) { guard renaming == nil else { return .ignored }; dismiss(); return .handled }
        .onKeyPress(characters: CharacterSet(charactersIn: "hH"), phases: .down) { _ in
            renaming == nil ? hold() : .ignored
        }
        .onChange(of: renaming) { _, id in
            // The field took the focus; hand it back so ↑ ↓ ↵ work again.
            if id == nil { keyboardFocus = true }
        }
        // Hiding names takes the field away; the edit ends with it, or the
        // keys above would stay handed to a field that's gone.
        .onChange(of: model.privacyMode) { _, hidden in
            if hidden { renaming = nil }
        }
        // Opening the popover IS the retry (owner 2026-08-08): a dead
        // connection kicks the start machine silently; the two gates that
        // need a human keep their own screens and are never auto-retried.
        .onAppear {
            keyboardFocus = true
            Task { await spend.refresh() }
            if model.status == .down, model.startGate == nil {
                startTries += 1
                Task { await model.ensureRunning() }
            }
        }
        .onDisappear {
            if offerVisible { offerShown = true }
            renaming = nil
        }
    }

    // MARK: - content

    /// The tallest the list gets before it scrolls; the footer sits below.
    static let listCap: CGFloat = 560

    /// Many accounts with many limits can outgrow the screen: the list
    /// scrolls then, and only then. The menu bar sizes its window to the
    /// SMALLEST height the view accepts, and a scroller with no height of
    /// its own shrinks to nothing there: the window opened with only the
    /// footer. So the list stays a plain stack, measured, and becomes a
    /// scroller of a fixed height only once it is taller than the cap.
    @ViewBuilder private var list: some View {
        if let height = listHeight, height > Self.listCap {
            ScrollView { measuredContent }
                .frame(height: Self.listCap)
        } else {
            measuredContent
        }
    }

    private var measuredContent: some View {
        content
            .fixedSize(horizontal: false, vertical: true)
            .onGeometryChange(for: CGFloat.self, of: { $0.size.height }) { listHeight = $0 }
    }

    @ViewBuilder private var content: some View {
        switch model.status {
        case .down, .starting, .connecting:
            notWatching
        case .live:
            if model.accounts.isEmpty {
                firstRun
            } else {
                live
            }
        }
    }

    private var live: some View {
        VStack(alignment: .leading, spacing: 0) {
            if let g = model.glance {
                let active = model.accounts.first { $0.id == g.accountID }
                GlanceHero(glance: g, action: heroAction(g),
                           limits: active?.lane?.limits ?? [],
                           email: active.flatMap { model.emailLine(for: $0) },
                           rename: active.flatMap { renameHandle($0) })
                    .contextMenu { if let active { renameMenu(active) } }
                    .padding(.horizontal, 16)
                    .padding(.top, 16)
                    .padding(.bottom, 16)
                // The handoff's Hold rides the verdict row; every other Next
                // line (switch now, switch back, undo hold, resume) stays.
                if let next = g.next, !(g.state == .handoff && next.action == "hold") {
                    GlanceNextLine(next: next, state: g.state, busy: busy(next),
                                   prominent: g.needsAction) {
                        Task { await model.perform(next) }
                    }
                    .padding(.horizontal, 14)
                    .padding(.bottom, 10)
                }
                if let offer = offerLine(g) {
                    offer.padding(.horizontal, 14).padding(.bottom, 10)
                }
                let credits = CreditSpend.total(model.accounts)
                if spend.figures != nil || credits != nil {
                    Divider()
                    SpendRow(figures: spend.figures, credits: credits)
                        .padding(.horizontal, 16)
                        .padding(.vertical, 12)
                }
            }
            let others = otherAccounts
            if !others.isEmpty {
                Divider()
                VStack(spacing: 0) {
                    let shown = Array(others.prefix(Self.maxRows))
                    let nameWidth = Self.nameWidth(shown.flatMap { $0.lane?.limits ?? [] })
                    ForEach(shown) { account in
                        row(account, nameWidth: nameWidth)
                    }
                    if others.count > Self.maxRows {
                        Text("\(others.count - Self.maxRows) more in the cockpit")
                            .font(.system(size: 11))
                            .foregroundStyle(.secondary)
                            .frame(maxWidth: .infinity, alignment: .leading)
                            .padding(.horizontal, 14)
                            .padding(.vertical, 6)
                    }
                }
                .padding(.vertical, 5)
            }
            if !model.stash.isEmpty {
                Divider()
                stashRows
            }
        }
    }

    /// Every account but the one you're on, in the order you put them —
    /// never re-sorted, so muscle memory holds.
    private var otherAccounts: [AccountState] {
        let active = model.glance?.accountID ?? model.state?.activeID
        return model.accounts.filter { $0.id != active }
    }

    /// One other account: its name, its email under it, and every limit it
    /// has. The right edge says where it stands ("Resting until 16:30") and
    /// turns into Switch under the pointer.
    private func row(_ account: AccountState, nameWidth: CGFloat) -> some View {
        let lane = account.lane
        let name = model.displayName(for: account)
        let switchable = !account.pinned && lane?.status != "signed_out"
        let pointed = hovered == account.id || highlighted == account.id
        let editing = renaming == account.id
        let limits = lane?.limits ?? []
        return HStack(alignment: .top, spacing: 9) {
            AvatarInitial(label: name, size: 22)
            VStack(alignment: .leading, spacing: 1) {
                HStack(alignment: .firstTextBaseline, spacing: 5) {
                    if let handle = renameHandle(account) {
                        AccountNameField(name: name, font: .system(size: 12.5, weight: .medium),
                                         editing: handle.editing, draft: handle.draft, commit: handle.commit)
                        if pointed, !editing {
                            RenameButton(action: handle.begin)
                        }
                    } else {
                        Text(name).font(.system(size: 12.5, weight: .medium)).lineLimit(1)
                    }
                    Spacer(minLength: 6)
                    if switchable, pointed, !editing {
                        Button(model.switchingID == account.id ? "Switching…" : "Switch") {
                            Task { await model.switchTo(account.id) }
                        }
                        .controlSize(.small)
                        .disabled(model.switchingID != nil)
                        .accessibilityIdentifier("switch-\(account.label)")
                    } else if let word = lane?.word, !word.isEmpty, !editing {
                        Text(word)
                            .font(.system(size: 11).monospacedDigit())
                            .foregroundStyle(.secondary)
                            .lineLimit(1)
                    }
                }
                // The Switch button is taller than the status word; a fixed
                // line height keeps the row from jumping under the pointer.
                .frame(height: 20)
                if let email = model.emailLine(for: account) {
                    Text(email)
                        .font(.system(size: 11))
                        .foregroundStyle(.secondary)
                        .lineLimit(1)
                        .truncationMode(.middle)
                }
                if !limits.isEmpty {
                    VStack(spacing: 5) {
                        ForEach(Array(limits.enumerated()), id: \.offset) { _, limit in
                            CompactLimitRow(limit: limit, drained: lane?.status == "stale",
                                            nameWidth: nameWidth)
                        }
                    }
                    .padding(.top, 6)
                }
            }
        }
        .padding(.horizontal, 14)
        .padding(.vertical, 8)
        .contentShape(Rectangle())
        .background(highlighted == account.id ? Color.primary.opacity(0.06) : .clear)
        .onHover { hovered = $0 ? account.id : (hovered == account.id ? nil : hovered) }
        .contextMenu { renameMenu(account) }
        // One element with its actions, as before — except while its name
        // is being typed, when the field has to be reachable.
        .accessibilityElement(children: editing ? .contain : .combine)
        .accessibilityAddTraits(switchable && !editing ? .isButton : [])
        .accessibilityAction(named: "Switch to \(name)") {
            if switchable { Task { await model.switchTo(account.id) } }
        }
        .accessibilityAction(named: "Rename") {
            if !model.privacyMode { beginRename(account) }
        }
        .accessibilityIdentifier("account-row-\(account.id)")
    }

    /// The limit-name column, wide enough for the longest name on any
    /// listed account ("5-hour", "Weekly", a model's name) and no wider —
    /// one width for the whole list, so every account's bars line up.
    static func nameWidth(_ limits: [LaneLimit]) -> CGFloat {
        let longest = limits.map(\.name.count).max() ?? 0
        return min(max(CGFloat(longest) * 6.2, 40), 84)
    }

    // MARK: - rename

    /// The in-place name editor for one account — nil while names are
    /// hidden (the row shows "Account 2", which isn't the name to edit).
    private func renameHandle(_ account: AccountState) -> GlanceHero.Rename? {
        guard !model.privacyMode else { return nil }
        return GlanceHero.Rename(
            editing: Binding(get: { renaming == account.id },
                             set: { on in
                                 if on { beginRename(account) } else if renaming == account.id { renaming = nil }
                             }),
            draft: $renameDraft,
            begin: { beginRename(account) },
            commit: { name in
                guard name.trimmingCharacters(in: .whitespaces) != account.label else { return }
                Task { await model.rename(account.id, to: name) }
            })
    }

    private func beginRename(_ account: AccountState) {
        renameDraft = account.label
        renaming = account.id
    }

    @ViewBuilder private func renameMenu(_ account: AccountState) -> some View {
        if !model.privacyMode {
            Button("Rename…") { beginRename(account) }
        }
    }

    /// The free user's one second chance: the first time a wall arrives while
    /// another account is ready, say what the autopilot would have done.
    /// Once, then never again — Pro lives in Settings after that.
    private func offerLine(_ g: Glance) -> AnyView? {
        guard g.state == .needsYou || g.state == .stopped, g.autopilot == "free",
              let would = g.would, !offerShown
        else { return nil }
        let at = Format.clock(would.at)
        return AnyView(
            Button {
                offerShown = true
                model.pendingOpenPaywall = true
                NativeCockpitWindowController.shared.open(fleet: model)
                dismiss()
            } label: {
                Text("The autopilot would do this at \(at) · Try it free")
                    .font(.system(size: 11))
                    .foregroundStyle(.secondary)
                    .underline()
            }
            .buttonStyle(.plain)
            .onAppear { offerVisible = true }
            .accessibilityIdentifier("glance-offer"))
    }

    /// The handoff's Hold, drawn beside the verdict it qualifies.
    private func heroAction(_ g: Glance) -> GlanceHero.HeroAction? {
        guard g.state == .handoff, let next = g.next, next.action == "hold", let label = next.label else { return nil }
        return GlanceHero.HeroAction(label: label, busy: busy(next)) {
            Task { await model.perform(next) }
        }
    }

    private func busy(_ next: GlanceNext) -> Bool {
        switch next.action {
        case "switch": return model.switchingID != nil
        default: return model.autopilotBusy != nil
        }
    }

    // MARK: - keyboard

    private func move(_ step: Int) {
        let ids = otherAccounts.prefix(Self.maxRows).map(\.id)
        guard !ids.isEmpty else { return }
        guard let cur = highlighted, let i = ids.firstIndex(of: cur) else {
            highlighted = step > 0 ? ids.first : ids.last
            return
        }
        highlighted = ids[(i + step + ids.count) % ids.count]
    }

    private func switchHighlighted() -> KeyPress.Result {
        guard let id = highlighted,
              let a = model.accounts.first(where: { $0.id == id }), !a.pinned,
              a.lane?.status != "signed_out"
        else { return .ignored }
        Task { await model.switchTo(id) }
        return .handled
    }

    private func hold() -> KeyPress.Result {
        guard let next = model.glance?.next, next.action == "hold" else { return .ignored }
        Task { await model.perform(next) }
        return .handled
    }

    // MARK: - not watching

    @ViewBuilder private var notWatching: some View {
        switch model.startGate {
        case .requiresApproval:
            gate(title: "macOS is blocking llmpilot from running in the background.",
                 body: "Turn it on in System Settings › General › Login Items & Extensions.",
                 button: "Open Login Items") { model.loginItems.openLoginItemsSettings() }
        case .moveToApplications:
            gate(title: "Move llmpilot to Applications.",
                 body: "Opened from a disk image or Downloads, macOS runs a temporary copy, and llmpilot can't watch from there.",
                 button: nil) {}
        case nil:
            VStack(alignment: .leading, spacing: 8) {
                Text("Not watching")
                    .font(.system(size: 28, weight: .semibold))
                    .foregroundStyle(.secondary)
                Text(stoppedLine)
                    .font(.system(size: 11.5))
                    .foregroundStyle(.secondary)
                    .fixedSize(horizontal: false, vertical: true)
                if model.status == .starting || model.status == .connecting {
                    HStack(spacing: 6) {
                        ProgressView().controlSize(.small)
                        Text("Starting…").font(.system(size: 11.5)).foregroundStyle(.secondary)
                    }
                    .accessibilityIdentifier("starting-line")
                } else if startTries >= 3 {
                    Text("llmpilot couldn't start watching.")
                        .font(.system(size: 12, weight: .semibold))
                    HStack {
                        Button("Try Again") {
                            startTries += 1
                            Task { await model.ensureRunning() }
                        }
                        Button("Copy Diagnostics") { copyDiagnostics() }
                    }
                    .controlSize(.small)
                } else {
                    Button("Start Watching") {
                        startTries += 1
                        Task { await model.ensureRunning() }
                    }
                    .controlSize(.large)
                    .accessibilityIdentifier("start-watching")
                }
            }
            .padding(14)
        }
    }

    private var stoppedLine: String {
        if let asOf = model.state?.asOf {
            let t = Format.clock(asOf)
            return "llmpilot's background helper stopped. These numbers are from \(t). Claude Code itself is unaffected."
        }
        return "Limits aren't updating and the autopilot can't switch. Claude Code itself is unaffected."
    }

    private func gate(title: String, body: String, button: String?, action: @escaping () -> Void) -> some View {
        VStack(alignment: .leading, spacing: 8) {
            Text(title).font(.system(size: 13, weight: .semibold))
                .fixedSize(horizontal: false, vertical: true)
            Text(body).font(.system(size: 11.5)).foregroundStyle(.secondary)
                .fixedSize(horizontal: false, vertical: true)
            if let button {
                Button(button, action: action).controlSize(.small)
            }
        }
        .padding(14)
    }

    private func copyDiagnostics() {
        let bundle = Bundle.main.infoDictionary?["CFBundleShortVersionString"] as? String ?? "?"
        var lines = ["llmpilot \(bundle)", "macOS \(ProcessInfo.processInfo.operatingSystemVersionString)"]
        if let err = model.lastError { lines.append("last error: \(err)") }
        NSPasteboard.general.clearContents()
        NSPasteboard.general.setString(lines.joined(separator: "\n"), forType: .string)
    }

    // MARK: - first run

    private var firstRun: some View {
        // The daemon also flags dirs whose account is already registered —
        // only unregistered ones get an Add row.
        let unregistered = model.detected.filter { !$0.registered }
        return VStack(alignment: .leading, spacing: 8) {
            Text("Add your Claude account")
                .font(.system(size: 15, weight: .semibold))
            Text("llmpilot reads the sign-in Claude Code already saved. Nothing leaves this Mac.")
                .font(.system(size: 11.5))
                .foregroundStyle(.secondary)
                .fixedSize(horizontal: false, vertical: true)
            if unregistered.isEmpty {
                Button("Sign In with Claude…") {
                    LoginWindowController.shared.open()
                    dismiss()
                }
                .controlSize(.large)
            } else {
                ForEach(unregistered) { d in
                    HStack {
                        VStack(alignment: .leading, spacing: 1) {
                            let dir = d.configDir.replacingOccurrences(of: NSHomeDirectory(), with: "~")
                            Text(d.email.isEmpty ? dir : d.email)
                                .font(.system(size: 12))
                                .lineLimit(1)
                            if !d.email.isEmpty {
                                // Middle truncation: config dirs differ at
                                // the tail.
                                Text(dir)
                                    .font(.system(size: 10, design: .monospaced))
                                    .foregroundStyle(.secondary)
                                    .lineLimit(1)
                                    .truncationMode(.middle)
                            }
                        }
                        Spacer()
                        if d.signedIn == false {
                            Button("Sign In Again") {
                                LoginWindowController.shared.open(email: d.email)
                            }
                            .controlSize(.small)
                        } else {
                            Button(model.adoptingDir == d.configDir ? "Adding…" : "Add") {
                                Task { await model.adopt(d.configDir) }
                            }
                            .controlSize(.small)
                            .disabled(model.adoptingDir != nil)
                        }
                    }
                }
                Text("macOS asks once per account to let llmpilot read it. Choose Always Allow.")
                    .font(.system(size: 10.5))
                    .foregroundStyle(.secondary)
                    .fixedSize(horizontal: false, vertical: true)
            }
        }
        .padding(14)
    }

    /// A switch kept sign-ins it couldn't place — say so and point at the
    /// cockpit, where they're added or deleted.
    private var stashRows: some View {
        VStack(alignment: .leading, spacing: 3) {
            ForEach(model.stash) { entry in
                HStack(spacing: 6) {
                    Text(entry.label?.isEmpty == false ? entry.label! : "Unknown account")
                        .font(.system(size: 11.5))
                        .lineLimit(1)
                    Spacer()
                    Text(entry.dead == true ? "Sign-in expired" : "Kept during a switch")
                        .font(.system(size: 11))
                        .foregroundStyle(.secondary)
                }
            }
            Text("Add or delete these in the cockpit.")
                .font(.system(size: 10.5))
                .foregroundStyle(.secondary)
        }
        .padding(.horizontal, 14)
        .padding(.vertical, 8)
        .accessibilityIdentifier("stash-rows")
    }

    // MARK: - footer

    private var footer: some View {
        HStack(spacing: 12) {
            Button {
                NativeCockpitWindowController.shared.open(fleet: model)
                dismiss()
            } label: {
                Text("Open Cockpit").font(.system(size: 12, weight: .medium))
            }
            .keyboardShortcut("o")
            Button {
                LoginWindowController.shared.open()
                dismiss()
            } label: {
                Text("Add Account…").font(.system(size: 12, weight: .medium))
            }
            .disabled(model.status != .live)
            .accessibilityIdentifier("add-account")
            Spacer()
            // ⌘R and ⌘, ride hidden buttons: a shortcut needs a control.
            Button("") { Task { try? await model.refresh() } }
                .keyboardShortcut("r").hidden().frame(width: 0)
            Button("") { openSettings() }
                .keyboardShortcut(",").hidden().frame(width: 0)
            Menu {
                Button("Settings…") { openSettings() }
                    .keyboardShortcut(",")
                pauseMenu
                Toggle("Hide Email Addresses", isOn: $model.privacyMode)
                Toggle("Start at Login", isOn: Binding(
                    get: { model.startAtLogin },
                    set: { on in Task { await model.setStartAtLogin(on) } }
                ))
                Divider()
                Button("Open Usage on claude.ai") { openWeb("https://claude.ai/settings/usage") }
                Button("Check Claude Status") { openWeb("https://status.claude.com") }
                Divider()
                Button("Check for Updates…", action: checkForUpdates)
                Divider()
                Button("Quit llmpilot") { NSApp.terminate(nil) }
                    .keyboardShortcut("q")
            } label: {
                Image(systemName: "gearshape")
                    .accessibilityLabel("More")
            }
            .menuStyle(.borderlessButton)
            .menuIndicator(.hidden)
            .frame(width: 26)
        }
        .buttonStyle(.borderless)
        .padding(.horizontal, 14)
        .padding(.vertical, 9)
        .onAppear { model.refreshLoginItemState() }
    }

    /// A pause always has an end. Only offered when the autopilot can run.
    @ViewBuilder private var pauseMenu: some View {
        switch model.glance?.autopilot {
        case "paused":
            Button("Resume Autopilot") { Task { await model.run(.resume) } }
        case "on":
            Menu("Pause Autopilot") {
                Button("For 1 Hour") { Task { await model.run(.pause(until: Date().addingTimeInterval(3600))) } }
                Button("Until Tomorrow 09:00") { Task { await model.run(.pause(until: Self.tomorrowNine())) } }
            }
        default:
            EmptyView()
        }
    }

    static func tomorrowNine(now: Date = Date(), calendar: Calendar = .current) -> Date {
        let tomorrow = calendar.date(byAdding: .day, value: 1, to: now) ?? now
        return calendar.date(bySettingHour: 9, minute: 0, second: 0, of: tomorrow) ?? tomorrow
    }

    private func openWeb(_ s: String) {
        if let url = URL(string: s) { NSWorkspace.shared.open(url) }
        dismiss()
    }

    private func openSettings() {
        SettingsWindowController.shared.open(fleet: model)
        dismiss()
    }
}
