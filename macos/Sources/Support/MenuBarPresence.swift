import AppKit

/// Whether llmpilot's menu bar icon is actually visible. macOS hides menu
/// bar extras first when space runs out — behind the notch, or switched off
/// in System Settings › Menu Bar — and an app that lives in the menu bar
/// must say so instead of seeming to vanish (design v2).
enum MenuBarPresence {
    /// The status item's own window, found by class name: MenuBarExtra keeps
    /// its NSStatusItem private.
    @MainActor static func statusItemWindows() -> [NSWindow] {
        NSApp.windows.filter { String(describing: type(of: $0)).contains("NSStatusBarWindow") }
    }

    /// Pure judgement over what the window reports, so it is testable.
    /// Hidden when there is no status item window, it isn't visible, or it
    /// sits in the notch's dead zone between the screen's two top areas.
    static func hidden(windowFrames: [NSRect], visible: [Bool], notchGap: ClosedRange<CGFloat>?) -> Bool {
        guard !windowFrames.isEmpty else { return true }
        for (frame, isVisible) in zip(windowFrames, visible) {
            guard isVisible else { continue }
            if let gap = notchGap, gap.contains(frame.midX) { continue }
            return false
        }
        return true
    }

    @MainActor static func isHidden() -> Bool {
        // The whole menu bar is away (a full-screen app, or auto-hide):
        // that's not llmpilot's icon being hidden.
        guard NSMenu.menuBarVisible() else { return false }
        let wins = statusItemWindows()
        let frames = wins.map(\.frame)
        let visible = wins.map { $0.isVisible && $0.occlusionState.contains(.visible) }
        var gap: ClosedRange<CGFloat>?
        if let screen = wins.first?.screen ?? NSScreen.main,
           let left = screen.auxiliaryTopLeftArea, let right = screen.auxiliaryTopRightArea,
           left.maxX < right.minX
        {
            gap = left.maxX...right.minX
        }
        return hidden(windowFrames: frames, visible: visible, notchGap: gap)
    }

    /// System Settings › Menu Bar, where the user decides which extras show.
    static let settingsURL = URL(string: "x-apple.systempreferences:com.apple.ControlCenter-Settings.extension")!
}
