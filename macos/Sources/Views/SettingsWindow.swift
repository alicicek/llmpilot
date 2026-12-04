import SwiftUI

/// The real Settings window (design v2): opened with ⌘, from anywhere —
/// the menu bar, the cockpit, the app menu — with four panes, reopening on
/// the last one used. Values the app can work out itself get a caption, not
/// a picker; system preferences are reached by link, never duplicated.
enum SettingsPane: String, CaseIterable, Identifiable {
    case general, autopilot, statusLine, pro
    var id: String { rawValue }

    var title: String {
        switch self {
        case .general: return "General"
        case .autopilot: return "Autopilot"
        case .statusLine: return "Status Line"
        case .pro: return "Pro"
        }
    }

    var symbol: String {
        switch self {
        case .general: return "gearshape"
        case .autopilot: return "arrow.triangle.2.circlepath"
        case .statusLine: return "terminal"
        case .pro: return "star"
        }
    }
}

/// The autopilot's timing: how far ahead of the wall it switches. Maps to
/// config.json `runway_minutes`; nil is the default (8).
enum SwitchTiming: Int, CaseIterable, Identifiable {
    case earlier = 15, normal = 8, later = 4
    var id: Int { rawValue }
    var title: String {
        switch self {
        case .earlier: return "Earlier"
        case .normal: return "Normal"
        case .later: return "Later"
        }
    }

    var caption: String { "≈ \(rawValue) min ahead, judged from your live pace. You can hold any switch." }

    static func from(runwayMinutes: Int?) -> SwitchTiming {
        guard let m = runwayMinutes else { return .normal }
        return allCases.min { abs($0.rawValue - m) < abs($1.rawValue - m) } ?? .normal
    }
}

struct SettingsWindowView: View {
    @ObservedObject var fleet: FleetViewModel
    @StateObject private var settings: SettingsModel
    @StateObject private var cockpit: CockpitViewModel
    @StateObject private var licenseModel: LicenseAccountModel
    @StateObject private var statusline: StatuslineEditorModel
    /// The last pane used — kept in the fleet's own defaults suite, so a
    /// sandboxed run never touches the real app's.
    @AppStorage private var paneRaw: String
    @AppStorage("showHistory") private var showHistory = true
    @State private var touchesOpen = false

    init(fleet: FleetViewModel, api: CockpitDaemonAPI & DaemonAPI = HTTPDaemonClient()) {
        self.fleet = fleet
        _paneRaw = AppStorage(wrappedValue: SettingsPane.general.rawValue, Self.paneKey, store: fleet.defaults)
        let cockpit = CockpitViewModel(api: api, analyticsCache: .standard)
        _cockpit = StateObject(wrappedValue: cockpit)
        _settings = StateObject(wrappedValue: SettingsModel(api: api))
        let license = LicenseAccountModel(api: api)
        license.onReload = { Task { await cockpit.loadLicense() } }
        _licenseModel = StateObject(wrappedValue: license)
        _statusline = StateObject(wrappedValue: StatuslineEditorModel(api: api))
    }

    static let paneKey = "settingsPane"

    private var pane: Binding<SettingsPane> {
        Binding(get: { SettingsPane(rawValue: paneRaw) ?? .general }, set: { paneRaw = $0.rawValue })
    }

    var body: some View {
        TabView(selection: pane) {
            general.tabItem { Label(SettingsPane.general.title, systemImage: SettingsPane.general.symbol) }
                .tag(SettingsPane.general)
            autopilot.tabItem { Label(SettingsPane.autopilot.title, systemImage: SettingsPane.autopilot.symbol) }
                .tag(SettingsPane.autopilot)
            VStack(alignment: .leading, spacing: 12) {
                HStack(alignment: .firstTextBaseline) {
                    Text(SettingsCopy.statuslineHint(installed: false))
                        .font(.system(size: 12))
                        .foregroundStyle(.secondary)
                    Spacer()
                    StatuslineInstallControl(model: settings.statuslineInstall)
                        .frame(maxWidth: 260, alignment: .trailing)
                }
                StatuslineEditorView(model: statusline, offline: fleet.status != .live)
            }
                .padding(20)
                .tabItem { Label(SettingsPane.statusLine.title, systemImage: SettingsPane.statusLine.symbol) }
                .tag(SettingsPane.statusLine)
            pro.tabItem { Label(SettingsPane.pro.title, systemImage: SettingsPane.pro.symbol) }
                .tag(SettingsPane.pro)
        }
        .frame(width: 640)
        .frame(minHeight: 420)
        .task {
            await settings.load()
            await cockpit.loadLicense()
        }
        .sheet(isPresented: $touchesOpen) {
            VStack(alignment: .trailing, spacing: 12) {
                TouchesSheet()
                Button("Done") { touchesOpen = false }.keyboardShortcut(.defaultAction)
            }
            .padding(20)
        }
    }

    // MARK: - panes

    private var general: some View {
        Form {
            Toggle("Start at login", isOn: Binding(
                get: { fleet.startAtLogin },
                set: { on in Task { await fleet.setStartAtLogin(on) } }))
            Section {
                Toggle(SettingsCopy.usageNotifications, isOn: Binding(
                    get: { settings.notifOn },
                    set: { on in
                        settings.setUsageNotifications(on)
                        if on { Task { await NoticeNotifier.shared.requestPermission() } }
                    }))
                    .disabled(!settings.loaded)
                    .accessibilityIdentifier("settings-usage-notifications")
                caption(SettingsCopy.notificationsHint)
                Button(SettingsCopy.openNotificationSettings) {
                    if let url = URL(string: "x-apple.systempreferences:com.apple.Notifications-Settings.extension?id=dev.llmpilot.menubar") {
                        NSWorkspace.shared.open(url)
                    }
                }
                .buttonStyle(.link)
            }
            Section {
                Toggle("Hide email addresses", isOn: $fleet.privacyMode)
                caption("Shows \u{201C}Account 2\u{201D} instead, for screen sharing.")
                Toggle(SettingsCopy.showHistory, isOn: $showHistory)
                    .accessibilityIdentifier("settings-show-history")
                caption(SettingsCopy.showHistoryHint)
            }
            Section {
                Button("What llmpilot Touches…") { touchesOpen = true }
                    .accessibilityIdentifier("settings-touches")
            }
            if let err = settings.err { caption(err) }
        }
        .formStyle(.grouped)
    }

    private var autopilot: some View {
        let running = SettingsSheet.autopilotRunning(license: cockpit.license)
        let timing = SwitchTiming.from(runwayMinutes: settings.config?.autopilot?.runwayMinutes)
        let fixed = settings.thresholdPercent != nil
        return Form {
            Section {
                if running {
                    Toggle(SettingsCopy.autoSwitch, isOn: Binding(get: { settings.autoOn }, set: settings.setAutoSwitch))
                        .disabled(!settings.loaded)
                        .accessibilityIdentifier("settings-auto-switch")
                    caption(fixed ? SettingsCopy.autoSwitchHint(settings.thresholdPercent) : timing.caption)
                    if !fixed {
                        Picker("Timing", selection: Binding(get: { timing }, set: settings.setTiming)) {
                            ForEach(SwitchTiming.allCases) { Text($0.title).tag($0) }
                        }
                        .disabled(!settings.loaded || !settings.autoOn)
                        .accessibilityIdentifier("settings-timing")
                    }
                    Toggle("Use expiring quota first", isOn: Binding(
                        get: { settings.preferExpiring }, set: settings.setPreferExpiring))
                        .disabled(!settings.loaded || !settings.autoOn)
                        .accessibilityIdentifier("settings-prefer-expiring")
                    caption("Prefers accounts whose weekly limit resets soonest, so quota that's about to expire gets used.")
                } else {
                    LabeledContent(SettingsCopy.autoSwitch) {
                        if SettingsSheet.autopilotOfferable(license: cockpit.license) {
                            Button(SettingsCopy.autoSwitchOffer) { turnOn() }
                        }
                    }
                    caption(cockpit.license?.available == false
                            ? SettingsCopy.autoSwitchNotInBuild : SettingsCopy.autoSwitchNeedsAutopilot)
                }
            }
            Section("Fresh windows") {
                caption("Keep it rolling keeps to working hours, 09:00–20:00, never through the night. Turn it on per account in the cockpit.")
            }
            if let err = settings.err { caption(err) }
        }
        .formStyle(.grouped)
    }

    private var pro: some View {
        Form {
            LicenseCardView(license: cockpit.license, offline: fleet.status != .live, model: licenseModel,
                            onTurnOn: turnOn)
        }
        .formStyle(.grouped)
    }

    private func caption(_ text: String) -> some View {
        Text(text)
            .font(.system(size: 11))
            .foregroundStyle(.secondary)
            .fixedSize(horizontal: false, vertical: true)
    }

    /// The paywall lives in the cockpit: Settings hands over to it.
    private func turnOn() {
        fleet.pendingOpenPaywall = true
        NativeCockpitWindowController.shared.open(fleet: fleet)
    }
}

/// The Settings window, one per app, reopened in place.
@MainActor
final class SettingsWindowController: NSWindowController {
    static let shared = SettingsWindowController()

    /// Opens Settings, on `pane` when given. A closed window reopens with
    /// fresh models, so a license id shown last time is hidden again.
    func open(fleet: FleetViewModel, pane: SettingsPane? = nil) {
        if let pane { fleet.defaults.set(pane.rawValue, forKey: SettingsWindowView.paneKey) }
        if window == nil || window?.isVisible == false {
            let host = NSHostingController(rootView: SettingsWindowView(fleet: fleet))
            if let win = window {
                win.contentViewController = host
            } else {
                let win = NSWindow(contentViewController: host)
                win.title = "Settings"
                win.styleMask = [.titled, .closable]
                win.isReleasedWhenClosed = false
                win.setFrameAutosaveName("llmpilot-settings")
                window = win
            }
        }
        NSApp.activate(ignoringOtherApps: true)
        window?.makeKeyAndOrderFront(nil)
    }
}
