import Combine
import SwiftUI

// Native port of web/src/shell/DoctorPanel.tsx — the health sweep, rendered.
// It shows exactly what `llmpilot doctor` prints and repairs nothing itself:
// every button here is a verb the daemon's doctor engine already accepts.
//
// The one rule that outranks tidiness (DoctorPanel.tsx:9-11): a check that
// could not run is shown as NOT CHECKED, never folded into the all-clear.
// "No problems found" is only printed when every check actually ran.

/// Mirrors web/src/App.tsx's `doctorKey` (App.tsx:57-63): changes exactly
/// when something the sweep would report changes — a re-login clears a
/// quarantine, a move flips a lane from watched to switchable, a poll marks
/// an account stale — all of which ride `DaemonState` without changing a
/// count. Deliberately excludes `asOf`: that changes on every SSE push, and
/// each sweep costs one Keychain read per account, so this refetches on
/// health, not on the clock.
func doctorReloadKey(state: DaemonState) -> String {
    let accounts = state.accounts
        .map { account -> String in
            let stale = account.stale == true ? 1 : 0
            let pinned = account.pinned ? 1 : 0
            // JS `a.token_note ? 1 : 0` is falsy on both nil AND "" — mirror
            // that exactly, not just presence.
            let tokenNote = (account.tokenNote?.isEmpty == false) ? 1 : 0
            return "\(account.id):\(stale):\(pinned):\(tokenNote)"
        }
        .joined(separator: ",")
    let stash = state.stash
    return "\(accounts)|\(stash.count):\(stash.filter { $0.dead == true }.count)"
}

/// Mirrors web/src/board/severity.ts `findingSeverity`: the doctor's finding
/// severities ride the SAME shipped severity trio — an informational finding
/// is calm on purpose, a watched lane is a feature, not a fault.
func findingSeverityBand(_ severity: String) -> CockpitTheme.SeverityBand {
    switch severity {
    case "critical": return .crit
    case "warning": return .warn
    default: return .calm
    }
}

/// Drives the native Doctor panel: owns the report, the sweep-failure state,
/// per-finding busy/error state, and the reload-key gate that keeps the
/// sweep from re-running on every SSE tick. Mirrors DoctorPanel.tsx's
/// `useState` + `useEffect(load, [reloadKey])` (lines 34-61), including the
/// strict 4-branch headline (never overstate fleet health, lines 96-105) and
/// the switch verb's empty-target guard (lines 115-126).
@MainActor
final class DoctorPanelModel: ObservableObject {
    @Published private(set) var report: DoctorReport?
    /// A sweep that could not run is itself news — hiding the panel would
    /// render as "nothing to report", the false all-clear by omission
    /// (DoctorPanel.tsx:35-36).
    @Published private(set) var sweepErr: String?
    @Published private(set) var busyFindingID: String?
    @Published var actionErr: String?

    private let api: CockpitDaemonAPI & DaemonAPI
    private let onAddAccount: () -> Void
    /// "Sign in again" for one account — the integrator pre-fills its email.
    private let onSignInAgain: (String) -> Void
    private let onReviewStash: () -> Void
    private var lastReloadKey: String?

    /// U5: the statusline note's remedy is a BUTTON here (the daemon runs
    /// the CLI verb's writer), not a command to type — on an app-only
    /// install `llmpilot` is not on PATH. After a write lands the sweep
    /// re-runs so the resolved note leaves the screen.
    private(set) lazy var statuslineInstall = StatuslineInstallModel(api: api) { [weak self] in
        Task { await self?.load() }
    }

    /// "Move into the fleet" runs here, not in Add account: that sheet is
    /// only the sign-in now, and signing in leaves a watched lane watched.
    /// Same two-click consent as the "Pro is on" screen's make-switchable.
    let move: ActivationMoveModel
    private var moveObservation: AnyCancellable?

    init(
        api: CockpitDaemonAPI & DaemonAPI,
        onAddAccount: @escaping () -> Void,
        onSignInAgain: @escaping (String) -> Void = { _ in },
        onReviewStash: @escaping () -> Void
    ) {
        self.api = api
        self.onAddAccount = onAddAccount
        self.onSignInAgain = onSignInAgain
        self.onReviewStash = onReviewStash
        move = ActivationMoveModel(api: api)
        // A landed move resolves the finding — re-run the sweep so it leaves.
        move.onMoved = { [weak self] in await self?.load() }
        // The rows read `move`'s armed/busy state but views observe THIS
        // model — republish (AskMachine's winback precedent).
        moveObservation = move.objectWillChange.sink { [weak self] _ in
            self?.objectWillChange.send()
        }
    }

    /// Reloads unconditionally — callers gate through `reloadIfKeyChanged`.
    /// Returns false ONLY when the sweep was cancelled (view teardown or a
    /// key change mid-flight): a cancelled sweep is not a failed sweep — the
    /// last good report stays, no error is written, and the caller rolls the
    /// key back so the next `.task` fire retries instead of short-circuiting.
    /// Without this, one SSE blip during a slow sweep left the panel stuck on
    /// "could not check the fleet" quoting a raw CancellationError until the
    /// app restarted.
    @discardableResult
    func load() async -> Bool {
        do {
            let r = try await api.doctor()
            // Mirrors web/src/api.ts fetchDoctor (lines 333-338): a sweep
            // always runs a fixed list of checks, so a report with none is
            // not a health report — treat it as a sweep failure, never "all
            // 0 checks ran".
            guard !r.checks.isEmpty else {
                report = nil
                sweepErr = "llmpilot answered without running any checks"
                return true
            }
            report = r
            sweepErr = nil
            // The sweep is the truth: a partial move is its own finding
            // ("may still exist in two places"), so an earlier move's note
            // must not outlive the sweep that replaced it.
            move.clearNotes()
            // The statusline note is back after an install landed: give
            // the row its button again instead of a stale "Installed —".
            if r.findings.contains(where: { $0.remedy.verb == "install_statusline" }) {
                statuslineInstall.reset()
            }
            return true
        } catch is CancellationError {
            return false
        } catch {
            report = nil
            sweepErr = error.localizedDescription
            return true
        }
    }

    /// The React effect's dependency-array gate (DoctorPanel.tsx:61):
    /// reload only when the derived key changes, so an SSE tick that doesn't
    /// touch fleet health never re-triggers a sweep.
    func reloadIfKeyChanged(_ key: String) async {
        guard key != lastReloadKey else { return }
        lastReloadKey = key
        if await !load() {
            // Cancelled mid-flight — un-burn the key so the next fire retries.
            lastReloadKey = nil
        }
    }

    // MARK: - remedy verbs (DoctorPanel.tsx `action`, lines 107-130)

    enum RemedyAction: Equatable {
        case addAccount
        /// Sign in again to one known account (the finding's target id).
        case signInAgain(accountID: String)
        case reviewStash
        case switchTo(target: String, findingID: String)
        /// Move the sign-in in one folder into the fleet — two clicks, the
        /// consequence stated between them.
        case moveIntoFleet(dir: String)
        /// The daemon installs the statusline (U5) — rendered as
        /// `StatuslineInstallControl`, which owns the consent step.
        case installStatusline
        case none
    }

    func remedyAction(for finding: DoctorFinding) -> RemedyAction {
        switch finding.remedy.verb {
        case "sign_in_again":
            if let target = finding.remedy.target, !target.isEmpty {
                return .signInAgain(accountID: target)
            }
            return .addAccount
        case "move_into_fleet":
            // Both findings that offer it name the folder; with no folder
            // there is nothing to move, so no button.
            guard let target = finding.remedy.target, !target.isEmpty else { return .none }
            return .moveIntoFleet(dir: target)
        case "register_account":
            return .addAccount
        case "review_stash":
            return .reviewStash
        case "install_statusline":
            return .installStatusline
        case "switch":
            // The daemon never emits "switch" for a pinned target, so this
            // can only ever call a switch the engine accepts — guarded here
            // too: empty/nil target means no button, no API call.
            guard let target = finding.remedy.target, !target.isEmpty else { return .none }
            return .switchTo(target: target, findingID: finding.id)
        default:
            return .none
        }
    }

    func run(_ action: RemedyAction) {
        switch action {
        case .addAccount:
            onAddAccount()
        case let .signInAgain(accountID):
            onSignInAgain(accountID)
        case .reviewStash:
            onReviewStash()
        case let .switchTo(target, findingID):
            guard !target.isEmpty else { return }
            busyFindingID = findingID
            actionErr = nil
            Task {
                do {
                    try await api.switchAccount(to: target)
                    await load() // a resolved finding must not linger
                } catch {
                    actionErr = error.localizedDescription
                }
                busyFindingID = nil
            }
        case let .moveIntoFleet(dir):
            move.requestMove(dir)
        case .installStatusline:
            statuslineInstall.install()
        case .none:
            break
        }
    }

    /// Findings that need a fix (warnings and criticals) — the "N to fix"
    /// count. Notes and checks that couldn't run aren't something to fix.
    var toFix: Int { report?.problems ?? 0 }

    /// The first finding a button can fix — Today's one-line banner.
    var firstFixable: DoctorFinding? {
        report?.findings.first { f in
            f.severity != "info" && { if case .none = remedyAction(for: f) { return false }; return true }()
        }
    }

    /// One action at a time: a switch or a move in flight greys every button.
    var actionBusy: Bool { busyFindingID != nil || move.busyDir != nil }

    func remedyLabel(for finding: DoctorFinding) -> String {
        switch remedyAction(for: finding) {
        case let .moveIntoFleet(dir):
            if move.busyDir == dir { return AddAccountCopy.moving }
            if move.confirmDir == dir { return AddAccountCopy.moveConfirm }
        case .addAccount where finding.remedy.verb == "register_account":
            // The daemon's label may promise the sign-ins already on this
            // Mac (the CLI's `llmpilot init`); here the button opens the
            // sign-in.
            return "Add a Claude account"
        default:
            break
        }
        return busyFindingID == finding.id ? "Working…" : finding.remedy.label
    }

    /// The leave-the-folder warning, shown only while a move is armed.
    func moveWarning(for finding: DoctorFinding) -> String? {
        guard case let .moveIntoFleet(dir) = remedyAction(for: finding), move.confirmDir == dir else { return nil }
        return AddAccountCopy.moveWarning(dir)
    }

    /// Why the last move failed, until the next sweep.
    var moveNotes: [String] { move.notes.keys.sorted().compactMap { move.notes[$0] } }

    // MARK: - derived (DoctorPanel.tsx lines 86-105)

    var notChecked: [DoctorCheck] { (report?.checks ?? []).filter { $0.state == "not_checked" } }
    var ran: [DoctorCheck] { (report?.checks ?? []).filter { $0.state != "not_checked" } }
    var notes: Int { (report?.findings.count ?? 0) - (report?.problems ?? 0) }

    /// U4 (audit 2026-10-02): with notes only, the card is ONE line and the
    /// board leads — the list opens on "N notes". A problem, an unchecked
    /// item, or an engine verdict that is not `clean` (the "does not add
    /// up" headline) keeps the list open: those are the card's reason to
    /// exist, and folding findings behind an inconsistent report would
    /// hide exactly what the headline warns about (review 2026-10-03).
    static func notesCollapse(clean: Bool, problems: Int, notChecked: Int, notes: Int) -> Bool {
        clean && problems == 0 && notChecked == 0 && notes > 0
    }

    var notesCollapsible: Bool {
        guard let report else { return false }
        return Self.notesCollapse(clean: report.clean, problems: report.problems, notChecked: notChecked.count, notes: notes)
    }

    /// Defence in depth (DoctorPanel.tsx:92-94): the all-clear needs BOTH
    /// the engine's verdict and no unchecked item in the list the user can
    /// see.
    var allClear: Bool {
        guard let report else { return false }
        return report.clean && notChecked.isEmpty && report.problems == 0
    }

    /// The strict 4-branch headline. Order matters — branch 4 exists to
    /// never overstate fleet health (DoctorPanel.tsx:96-105).
    var headline: String {
        guard let report else { return "" }
        if allClear {
            return "No problems found — all \(report.checks.count) checks ran."
        }
        if report.problems > 0 {
            return "\(report.problems) problem\(report.problems == 1 ? "" : "s") found"
        }
        if !notChecked.isEmpty {
            return "No problems found, but \(notChecked.count) of \(report.checks.count) checks could not run"
        }
        return "This report doesn't add up — llmpilot can't confirm your accounts are healthy."
    }

    /// DoctorPanel.tsx:200-203's not-checked header — singular/plural
    /// "this"/"these" — split out so it is independently testable.
    var notCheckedHeader: String {
        "Not checked (\(notChecked.count)) — llmpilot could not look at " +
            "\(notChecked.count == 1 ? "this" : "these"):"
    }
}

// MARK: - shared inline warn/error box

/// The tinted warn card shared by the sweep-failure state, the not-checked
/// block, and the inline action-error line — one box style, three callers,
/// matching the web's repeated `border-warnbd bg-warnbg` treatment.
struct CockpitWarnBox<Content: View>: View {
    @ViewBuilder var content: Content

    var body: some View {
        content
            .padding(.horizontal, 12)
            .padding(.vertical, 8)
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(CockpitTheme.warnBg)
            .overlay(RoundedRectangle(cornerRadius: 8).stroke(CockpitTheme.warnBd, lineWidth: 1))
            .clipShape(RoundedRectangle(cornerRadius: 8))
    }
}

// MARK: - view

struct DoctorPanelView: View {
    @ObservedObject var model: DoctorPanelModel
    let reloadKey: String

    @State private var checkedOpen = false
    /// U4: the notes list, when the card collapsed to its headline.
    @State private var notesOpen = false

    var body: some View {
        // NOT a bare Group: on first appearance sweepErr and report are both
        // nil, and a lifecycle modifier on a content-free subtree (EmptyView)
        // is not guaranteed to fire — which would mean load() never runs and
        // the panel stays invisible forever. The zero-height clear anchor
        // keeps the subtree real so `.task` always attaches (its firing is
        // pinned by DoctorPanelHostingTests).
        VStack(spacing: 0) {
            Color.clear.frame(height: 0)
            if let sweepErr = model.sweepErr {
                sweepFailureBox(sweepErr)
            } else if model.report != nil {
                panel
            }
        }
        .task(id: reloadKey) {
            await model.reloadIfKeyChanged(reloadKey)
        }
    }

    private func sweepFailureBox(_ message: String) -> some View {
        CockpitWarnBox {
            VStack(alignment: .leading, spacing: 2) {
                Text("llmpilot couldn't run its checks")
                    .font(.system(size: 12.5, weight: .bold))
                    .foregroundColor(CockpitTheme.warn)
                Text("\(message) — nothing here is a clean bill of health. Try again in a moment.")
                    .font(.system(size: 11))
                    .foregroundColor(CockpitTheme.warn)
            }
        }
    }

    private var panel: some View {
        VStack(alignment: .leading, spacing: 8) {
            let collapsed = model.notesCollapsible && !notesOpen
            HStack(alignment: .firstTextBaseline, spacing: 12) {
                Text(model.headline)
                    .font(CockpitTheme.numeric(12.5, weight: .bold))
                if model.notesCollapsible {
                    Button(action: { notesOpen.toggle() }) {
                        HStack(spacing: 3) {
                            Text("\(model.notes) note\(model.notes == 1 ? "" : "s")")
                            Image(systemName: notesOpen ? "chevron.down" : "chevron.right")
                                .font(.system(size: 8, weight: .semibold))
                        }
                    }
                    .buttonStyle(.plain)
                    .font(CockpitTheme.numeric(11, weight: .semibold))
                    .foregroundColor(CockpitTheme.sec)
                    .accessibilityIdentifier("doctor-notes-toggle")
                    .accessibilityLabel(notesOpen ? "Hide notes" : "Show notes")
                }
                Spacer()
                Button(checkedOpen ? "Hide what was checked" : "What was checked") {
                    checkedOpen.toggle()
                }
                .buttonStyle(.plain)
                .font(.system(size: 11, weight: .semibold))
                .foregroundColor(CockpitTheme.sec)
                .accessibilityIdentifier("doctor-what-was-checked")
            }

            if model.notes > 0, !model.notesCollapsible {
                Text("\(model.notes) note\(model.notes == 1 ? "" : "s") below.")
                    .font(CockpitTheme.numeric(11))
                    .foregroundColor(CockpitTheme.ter)
            }

            if let report = model.report, !report.findings.isEmpty, !collapsed {
                VStack(spacing: 0) {
                    ForEach(Array(report.findings.enumerated()), id: \.offset) { idx, finding in
                        findingRow(finding)
                        if idx != report.findings.count - 1 {
                            Divider().overlay(CockpitTheme.hairSoft)
                        }
                    }
                }
            }

            if !model.notChecked.isEmpty {
                notCheckedBox
            }

            if checkedOpen {
                Text("Checked: \(model.ran.map(\.title).joined(separator: " · "))")
                    .font(.system(size: 10.5))
                    .foregroundColor(CockpitTheme.ter)
            }

            if let err = model.actionErr {
                CockpitWarnBox {
                    Text(err).font(.system(size: 11)).foregroundColor(CockpitTheme.warn)
                }
            }

            ForEach(Array(model.moveNotes.enumerated()), id: \.offset) { _, note in
                CockpitWarnBox {
                    Text(note).font(.system(size: 11)).foregroundColor(CockpitTheme.warn)
                }
            }
        }
        .padding(16)
        .background(CockpitTheme.panel)
        .overlay(RoundedRectangle(cornerRadius: 8).stroke(CockpitTheme.hairSoft, lineWidth: 1))
        .clipShape(RoundedRectangle(cornerRadius: 8))
    }

    private func findingRow(_ finding: DoctorFinding) -> some View {
        let action = model.remedyAction(for: finding)
        let band = findingSeverityBand(finding.severity)
        return HStack(alignment: .top, spacing: 12) {
            VStack(alignment: .leading, spacing: 2) {
                HStack(spacing: 8) {
                    Text(severityWord(band))
                        .font(.system(size: 9.5, weight: .bold))
                        .textCase(.uppercase)
                        .padding(.horizontal, 6)
                        .padding(.vertical, 1)
                        .overlay(RoundedRectangle(cornerRadius: 4).stroke(severityBorderColor(band), lineWidth: 1))
                        .foregroundColor(severityTextColor(band))
                    Text(finding.title)
                        .font(.system(size: 12, weight: .semibold))
                        .lineLimit(1)
                }
                Text(finding.detail)
                    .font(.system(size: 11))
                    .foregroundColor(CockpitTheme.sec)
                if let warning = model.moveWarning(for: finding) {
                    Text(warning)
                        .font(.system(size: 10.5))
                        .foregroundColor(CockpitTheme.warn)
                        .fixedSize(horizontal: false, vertical: true)
                }
                if action == .none {
                    remedyFallback(finding.remedy)
                }
            }
            Spacer(minLength: 0)
            if action == .installStatusline {
                StatuslineInstallControl(model: model.statuslineInstall, filled: true)
                    .frame(maxWidth: 300, alignment: .trailing)
            } else if action != .none {
                let label = model.remedyLabel(for: finding)
                Button(action: { model.run(action) }) {
                    Text(label)
                        .font(.system(size: 11, weight: .semibold))
                        .foregroundColor(.white)
                        .padding(.horizontal, 10)
                        .padding(.vertical, 5)
                        // actionFill, not accTx (owner 2026-08-12): one blue for every
                        // primary action, and white-on-accTx fails contrast in dark mode.
                        .background(CockpitTheme.actionFill)
                        .clipShape(RoundedRectangle(cornerRadius: 6))
                }
                .buttonStyle(.plain)
                .opacity(model.actionBusy ? 0.5 : 1)
                .disabled(model.actionBusy)
                .accessibilityIdentifier("doctor-remedy-\(finding.id)")
                .accessibilityLabel(label)
            }
        }
        .padding(.vertical, 8)
    }

    private func remedyFallback(_ remedy: DoctorRemedy) -> some View {
        Group {
            if let command = remedy.command {
                Text(remedy.label + " · ") + Text(command).font(.system(size: 10.5, weight: .semibold, design: .monospaced))
            } else {
                Text(remedy.label)
            }
        }
        .font(.system(size: 10.5))
        .foregroundColor(CockpitTheme.ter)
    }

    private var notCheckedBox: some View {
        CockpitWarnBox {
            VStack(alignment: .leading, spacing: 4) {
                Text(model.notCheckedHeader)
                    .font(CockpitTheme.numeric(11, weight: .semibold))
                    .foregroundColor(CockpitTheme.warn)
                VStack(alignment: .leading, spacing: 2) {
                    ForEach(model.notChecked) { check in
                        Text("\(check.title) — \(check.why ?? "")")
                            .font(.system(size: 10.5))
                            .foregroundColor(CockpitTheme.warn)
                    }
                }
            }
        }
    }

    private func severityWord(_ band: CockpitTheme.SeverityBand) -> String {
        switch band {
        case .crit: return "Critical"
        case .warn: return "Warning"
        case .calm: return "Note"
        }
    }

    private func severityBorderColor(_ band: CockpitTheme.SeverityBand) -> Color {
        switch band {
        case .crit: return CockpitTheme.crit
        case .warn: return CockpitTheme.warnBd
        case .calm: return CockpitTheme.hairSoft
        }
    }

    private func severityTextColor(_ band: CockpitTheme.SeverityBand) -> Color {
        switch band {
        case .crit: return CockpitTheme.crit
        case .warn: return CockpitTheme.warn
        case .calm: return CockpitTheme.sec
        }
    }
}

// MARK: - preview

/// Preview-only stub — deliberately minimal (only `doctor()` is meaningful).
/// The full scriptable stub used by tests lives in Tests/StubCockpitAPI.swift
/// and cannot be reached from Sources (no @testable import across targets).
private final class PreviewDoctorAPI: CockpitDaemonAPI & DaemonAPI, @unchecked Sendable {
    var reportResult: DoctorReport?

    func baseURL() -> URL? { nil }
    func state() async throws -> DaemonState { throw DaemonError.down }
    func switchAccount(to id: String) async throws {}
    func detect() async throws -> [DetectedDir] { [] }
    func adopt(configDir: String) async throws {}
    func config() async throws -> DaemonConfig { DaemonConfig(autopilot: nil) }
    func reportMarker(present: Bool) async throws {}
    func events() -> AsyncThrowingStream<DaemonState, Error> { .init { $0.finish(throwing: DaemonError.down) } }

    func schedules() async throws -> [ScheduleRecord] { [] }
    func createSchedule(accountID: String, hour: Int, minute: Int, model: String?, effort: String?) async throws -> ScheduleRecord {
        throw DaemonError.down
    }
    func updateSchedule(id: String, hour: Int, minute: Int) async throws -> ScheduleRecord { throw DaemonError.down }
    func deleteSchedule(id: String) async throws {}
    func setWindowPlan(accountID: String, rolling: Bool, nextAt: Date?) async throws -> WindowPlan { throw DaemonError.down }
    func history(accountID: String, kind: String, scope: String?) async throws -> [HistorySample] { [] }
    func doctor() async throws -> DoctorReport {
        guard let reportResult else { throw DaemonError.down }
        return reportResult
    }
    func analytics(days: Int) async throws -> AnalyticsResponse { throw DaemonError.down }
    func statuslinePreview(width: Int?, tier: String, config: String?) async throws -> StatuslinePreviewResponse {
        throw DaemonError.down
    }
    func statuslineConfig() async throws -> StatuslineConfigResponse { throw DaemonError.down }
    func putStatuslineConfig(_ cfg: StatuslineConfig) async throws -> StatuslineConfigResponse { throw DaemonError.down }
    func statuslineSegments() async throws -> StatuslineSegmentsResponse { throw DaemonError.down }
    func statuslineSegmentPreview(config: String) async throws -> StatuslinePreviewResponse { throw DaemonError.down }
    func installStatusline(mode: StatuslineInstallMode?) async throws -> StatuslineInstallOutcome { throw DaemonError.down }
    func license(reveal: Bool) async throws -> LicenseInfo { throw DaemonError.down }
    func licenseQuote() async throws -> LicenseQuote { throw DaemonError.down }
    func licenseCheckout(rung: String, echo: QuoteEcho, remindDaysBefore: Int?) async throws -> CheckoutHandoff {
        throw DaemonError.down
    }
    func licenseCancel() async throws -> LicenseCancelResult { throw DaemonError.down }
    func licenseRecover(email: String) async throws {}
    func licenseClaim(token: String) async throws -> LicenseClaimResult { throw DaemonError.down }
    func stashAdopt(fingerprint: String, label: String?) async throws -> CockpitAccount { throw DaemonError.down }
    func stashDiscard(fingerprint: String) async throws {}
    func adoptMove(configDir: String, label: String?) async throws -> AdoptMoveResult { throw DaemonError.down }
    func cockpitConfig() async throws -> CockpitConfig { throw DaemonError.down }
    func putConfig(_ cfg: CockpitConfig) async throws -> CockpitConfig { throw DaemonError.down }
    func startBrowserLogin(email: String?) async throws -> BrowserLoginStart { throw DaemonError.down }
    func browserLoginStatus(attempt: String) async throws -> BrowserLoginStatus { throw DaemonError.down }
    func submitLoginCode(attempt: String, code: String) async throws { throw DaemonError.down }
    func cancelBrowserLogin(attempt: String) async throws {}
}

/// DoctorFinding has a custom `init(from:)` (CockpitModels.swift:107-116), so
/// no memberwise initializer is synthesized — build previews through the
/// same JSON decode path production uses instead.
private func previewFindingJSON(
    id: String, severity: String, title: String, detail: String, verb: String, target: String? = nil
) -> String {
    let targetFragment = target.map { ",\"target\":\"\($0)\"" } ?? ""
    return """
    {"id":"\(id)","check":"\(id)","severity":"\(severity)","title":"\(title)","detail":"\(detail)",
     "accounts":[],"remedy":{"verb":"\(verb)","label":"Fix it"\(targetFragment)}}
    """
}

private func previewCheckJSON(id: String, title: String, state: String, why: String? = nil) -> String {
    var s = "{\"id\":\"\(id)\",\"title\":\"\(title)\",\"state\":\"\(state)\""
    if let why { s += ",\"why\":\"\(why)\"" }
    s += "}"
    return s
}

private func previewReport(clean: Bool, problems: Int, findings: [String], checks: [String]) -> DoctorReport {
    let json = """
    {"as_of":"2026-08-07T12:00:00Z","clean":\(clean),"problems":\(problems),
     "findings":[\(findings.joined(separator: ","))],"checks":[\(checks.joined(separator: ","))]}
    """
    return try! DaemonDates.decoder().decode(DoctorReport.self, from: json.data(using: .utf8)!)
}

@MainActor
private func makeDoctorPreview(_ report: DoctorReport) -> DoctorPanelView {
    let api = PreviewDoctorAPI()
    api.reportResult = report
    let model = DoctorPanelModel(api: api, onAddAccount: {}, onReviewStash: {})
    return DoctorPanelView(model: model, reloadKey: "preview")
}

#Preview("All clear") {
    makeDoctorPreview(previewReport(
        clean: true, problems: 0, findings: [],
        checks: [previewCheckJSON(id: "c1", title: "Fleet reachable", state: "ok")]))
        .frame(width: 720).padding()
}

#Preview("Problems found") {
    makeDoctorPreview(previewReport(
        clean: false, problems: 1,
        findings: [previewFindingJSON(
            id: "f1", severity: "critical", title: "Account quarantined",
            detail: "mira's token was rejected.", verb: "sign_in_again")],
        checks: [previewCheckJSON(id: "c1", title: "Token validity", state: "finding")]))
        .frame(width: 720).padding()
}

#Preview("Not all checked") {
    makeDoctorPreview(previewReport(
        clean: true, problems: 0, findings: [],
        checks: [
            previewCheckJSON(id: "c1", title: "Fleet reachable", state: "ok"),
            previewCheckJSON(id: "c2", title: "Statusline install", state: "not_checked", why: "no terminal profile found"),
        ]))
        .frame(width: 720).padding()
}

#Preview("Does not add up") {
    // Contradiction on purpose: clean=false, problems=0, nothing unchecked —
    // branch 4 exists exactly for this daemon-side inconsistency.
    makeDoctorPreview(previewReport(
        clean: false, problems: 0, findings: [],
        checks: [previewCheckJSON(id: "c1", title: "Fleet reachable", state: "ok")]))
        .frame(width: 720).padding()
}
