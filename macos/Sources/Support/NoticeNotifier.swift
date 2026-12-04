import Foundation
import AppKit
import UserNotifications

/// Seam over `UNUserNotificationCenter` — the only calls a notifier ever
/// needs. Exists so `NoticeNotifier` can be driven by a recorder in tests,
/// and so the LLMPILOT_TEST interlock below has something to gate: under
/// test the real center is never constructed, never mind called.
protocol UNCenter: Sendable {
    func authorizationStatus() async -> UNAuthorizationStatus
    func requestAuthorization() async throws -> Bool
    /// Installs the presentation/response delegate (idempotent).
    func enableForegroundBanners()
    func add(_ notice: Notice) async throws
}

/// The real macOS notification center. Constructed only by `NoticeNotifier`'s
/// default, and only reached when the LLMPILOT_TEST interlock is off.
struct RealUNCenter: UNCenter {
    func authorizationStatus() async -> UNAuthorizationStatus {
        await UNUserNotificationCenter.current().notificationSettings().authorizationStatus
    }

    func requestAuthorization() async throws -> Bool {
        try await UNUserNotificationCenter.current().requestAuthorization(options: [.alert, .sound])
    }

    func enableForegroundBanners() {
        UNUserNotificationCenter.current().delegate = NoticeDelegate.shared
    }

    func add(_ notice: Notice) async throws {
        let center = UNUserNotificationCenter.current()
        let content = NoticeContent.make(notice)
        if let action = notice.action {
            // A category per distinct button: its title ("Switch to theo")
            // is part of the category, so register it before the post.
            let id = NoticeContent.categoryID(action)
            var cats = await center.notificationCategories()
            if !cats.contains(where: { $0.identifier == id }) {
                cats.insert(UNNotificationCategory(
                    identifier: id,
                    actions: [UNNotificationAction(identifier: action.id, title: action.title, options: [.foreground])],
                    intentIdentifiers: []))
                center.setNotificationCategories(cats)
            }
        }
        try await center.add(UNNotificationRequest(identifier: notice.id, content: content, trigger: nil))
    }
}

/// How a daemon notice becomes notification content: the title is the fact,
/// the thread is the account, the interruption level and sound are the
/// daemon's call (design v2: four kinds, at most one sound on a heavy day).
enum NoticeContent {
    static func make(_ notice: Notice) -> UNMutableNotificationContent {
        let content = UNMutableNotificationContent()
        content.title = notice.title
        content.body = notice.body
        if let account = notice.accountID, !account.isEmpty {
            content.threadIdentifier = account
        }
        content.interruptionLevel = level(notice.level)
        if notice.sound == true {
            content.sound = .default
        }
        if let action = notice.action {
            content.categoryIdentifier = categoryID(action)
            content.userInfo = ["action": action.id, "target": action.target ?? ""]
        }
        return content
    }

    static func level(_ raw: String?) -> UNNotificationInterruptionLevel {
        switch raw {
        case "time_sensitive": return .timeSensitive
        case "passive": return .passive
        default: return .active
        }
    }

    static func categoryID(_ action: NoticeAction) -> String { "llmpilot." + action.id + "." + action.title }
}

/// Presentation and response for llmpilot's notifications.
///
/// Presentation: when llmpilot is in front — the cockpit or the popover is
/// the key window — there's no banner; the view updates instead, and the
/// notice waits quietly in Notification Center. Otherwise a banner shows
/// even though the app is technically active (an LSUIElement app that just
/// opened a window can be "active" behind another app's full screen).
///
/// Response: the notice's one button runs the same action the app's own
/// control would (`onAction`); a plain click opens the cockpit.
final class NoticeDelegate: NSObject, UNUserNotificationCenterDelegate {
    static let shared = NoticeDelegate()

    /// (action id, target account) — wired by the app to FleetViewModel.
    var onAction: (@MainActor (String, String?) -> Void)?

    @MainActor static func llmpilotInFront() -> Bool {
        NSApp.isActive && NSApp.keyWindow?.isVisible == true
    }

    static func presentation(inFront: Bool, level: UNNotificationInterruptionLevel,
                             hasSound: Bool) -> UNNotificationPresentationOptions
    {
        if inFront || level == .passive { return [.list] }
        return hasSound ? [.banner, .list, .sound] : [.banner, .list]
    }

    func userNotificationCenter(
        _ center: UNUserNotificationCenter,
        willPresent notification: UNNotification
    ) async -> UNNotificationPresentationOptions {
        let content = notification.request.content
        let front = await MainActor.run { Self.llmpilotInFront() }
        return Self.presentation(inFront: front, level: content.interruptionLevel, hasSound: content.sound != nil)
    }

    func userNotificationCenter(
        _ center: UNUserNotificationCenter,
        didReceive response: UNNotificationResponse
    ) async {
        let info = response.notification.request.content.userInfo
        let target = (info["target"] as? String).flatMap { $0.isEmpty ? nil : $0 }
        let action = response.actionIdentifier == UNNotificationDefaultActionIdentifier
            ? "open" : response.actionIdentifier
        await MainActor.run { onAction?(action, target) }
    }
}

/// Posts daemon notices (from GET /v1/notices, via NoticeStream) through
/// UNUserNotificationCenter.
///
/// DELIVERY CONTRACT: the client subscribes to /v1/notices only while it can
/// actually deliver. `canDeliver()` is the subscribe gate; a denial means no
/// subscription, and with nobody subscribed the daemon stays silent — the
/// user's "no" is respected (it used to fall back to an AppleScript banner
/// that showed up as coming from Script Editor). `post` re-checks status per
/// notice and reports failure so a mid-stream revocation drops the
/// subscription.
///
/// This moves the authorization prompt from "first notice" to "notice client
/// start" — deliberate: the lazy prompt was exactly what made a denial
/// undetectable before the daemon had already committed to the subscriber.
///
/// LLMPILOT_TEST interlock (chunk 5B brief: never weaken, only extend): under
/// LLMPILOT_TEST=1 — or hosted under XCTest — this NEVER calls into
/// UNUserNotificationCenter, not even to ask for authorization: the sandboxed
/// e2e apps share the REAL bundle id, so a live system permission prompt on
/// the dev machine is forbidden. Under the interlock `canDeliver()` is false,
/// so the interlocked app also never SUBSCRIBES — which routes sandbox
/// notices to the daemon's slog stub where the e2e can observe them (the
/// pre-fix behavior had the sandbox app subscribing and dropping notices
/// invisibly).
@MainActor
final class NoticeNotifier {
    /// One instance app-wide: the notice client's subscribe gate and the
    /// UI's permission-prompt triggers must share authorization state.
    static let shared = NoticeNotifier()

    private let center: UNCenter
    private let testInterlocked: Bool
    private var prompted = false

    init(
        center: UNCenter = RealUNCenter(),
        testInterlocked: Bool =
            ProcessInfo.processInfo.environment["LLMPILOT_TEST"] == "1"
                || ProcessInfo.processInfo.environment["XCTestConfigurationFilePath"] != nil
    ) {
        self.center = center
        self.testInterlocked = testInterlocked
    }

    /// The subscribe gate. Under the interlock: false, center untouched.
    /// NEVER prompts — `.notDetermined` parks exactly like `.denied`, so the one
    /// system permission ask is not spent at app launch with zero context
    /// (delta re-review 2026-08-08: launch is the highest-denial-rate
    /// moment; `requestPermission()` below hangs it on user-visible moments
    /// instead). Callable repeatedly — a grant from System Settings or from
    /// `requestPermission` is picked up on the client's next poll.
    func canDeliver() async -> Bool {
        guard !testInterlocked else { return false }
        switch await center.authorizationStatus() {
        case .authorized, .provisional:
            center.enableForegroundBanners()
            return true
        default:
            return false
        }
    }

    /// The ONE permission ask, fired from moments where the user already
    /// understands what the app is: the end of first-run onboarding, and
    /// flipping Settings → "Usage notifications" on. Prompts only from
    /// `.notDetermined`, at most once per process; every other status is
    /// just reported. Interlocked: never touches the center.
    @discardableResult
    func requestPermission() async -> Bool {
        guard !testInterlocked else { return false }
        let status = await center.authorizationStatus()
        switch status {
        case .authorized, .provisional:
            center.enableForegroundBanners()
            return true
        case .notDetermined where !prompted:
            prompted = true
            let granted = (try? await center.requestAuthorization()) ?? false
            if granted { center.enableForegroundBanners() }
            return granted
        default:
            return false
        }
    }

    /// Posts one notice. Returns whether delivery LANDED — `false`
    /// (revoked mid-stream, a delivery error, or the interlock) tells the
    /// client to drop its subscription. Under the interlock this never
    /// touches `center` at all — not status, not add — so a recorder
    /// swapped in for a test can prove zero calls happened.
    func post(_ notice: Notice) async -> Bool {
        guard !testInterlocked else { return false }
        let status = await center.authorizationStatus()
        guard status == .authorized || status == .provisional else { return false }
        do {
            try await center.add(notice)
            return true
        } catch {
            return false
        }
    }
}

/// Owns the /v1/notices connection lifecycle: verify deliverability,
/// connect, ride NoticeStream until it drops, reconnect with exponential
/// backoff, forever. Mirrors FleetViewModel's own SSE loop (start()/
/// connectOnce()) in shape, but as an independent component — the notice
/// pipeline must keep running across a daemon restart without depending on
/// FleetViewModel's state.
@MainActor
final class NoticeClient {
    private let base: () -> URL?
    private let token: () -> String?
    private let notifier: NoticeNotifier
    private let minDelayNanos: UInt64
    private let maxDelayNanos: UInt64
    private var loop: Task<Void, Never>?

    // `notifier` has no default: a default VALUE of a @MainActor type is
    // evaluated in a synchronous, non-isolated context by the compiler (a
    // Swift actor-isolation rule, not a stylistic choice), which
    // `NoticeNotifier()` can't satisfy. Every caller — LLMPilotApp and every
    // test — already constructs one explicitly at its own (isolated) call
    // site instead.
    init(
        base: @escaping () -> URL? = { HTTPDaemonClient().baseURL() },
        token: @escaping () -> String? = { HTTPDaemonClient.installToken() },
        notifier: NoticeNotifier,
        minDelayNanos: UInt64 = 1_000_000_000,
        maxDelayNanos: UInt64 = 30_000_000_000
    ) {
        self.base = base
        self.token = token
        self.notifier = notifier
        self.minDelayNanos = minDelayNanos
        self.maxDelayNanos = maxDelayNanos
    }

    /// Starts the loop; a second call while already running no-ops. Safe to
    /// call once at app launch — a dropped stream, a daemon restart, or the
    /// port/token files not existing yet all just feed the same
    /// backoff-and-retry path, since `base()`/`token()` re-read
    /// daemon.port/daemon.token from disk on every attempt.
    func start() {
        guard loop == nil else { return }
        loop = Task { [weak self] in
            guard let self else { return }
            var delay = self.minDelayNanos
            while !Task.isCancelled {
                // Subscribe ONLY while deliverable: a denied or interlocked
                // notifier stays off the wire and re-checks at the max
                // interval (a later grant in System Settings is picked up).
                guard await self.notifier.canDeliver() else {
                    try? await Task.sleep(nanoseconds: self.maxDelayNanos)
                    continue
                }
                guard let base = self.base(), let token = self.token() else {
                    try? await Task.sleep(nanoseconds: delay)
                    delay = min(delay * 2, self.maxDelayNanos)
                    continue
                }
                do {
                    for try await notice in NoticeStream.connect(base: base, token: token) {
                        delay = self.minDelayNanos // a live notice proves the stream is healthy
                        guard await self.notifier.post(notice) else {
                            // Revoked mid-stream: drop the subscription
                            // (this one was already consumed — the
                            // unavoidable single loss at revocation).
                            break
                        }
                    }
                } catch {
                    // Falls through to the backoff below — connect() already
                    // folded every failure (down, non-200, drop) into a throw.
                }
                guard !Task.isCancelled else { break }
                try? await Task.sleep(nanoseconds: delay)
                delay = min(delay * 2, self.maxDelayNanos)
            }
        }
    }

    /// Cancels the loop — app teardown and tests.
    func stop() {
        loop?.cancel()
        loop = nil
    }

    deinit {
        loop?.cancel()
    }
}
