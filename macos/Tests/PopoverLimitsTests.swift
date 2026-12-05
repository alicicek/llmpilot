import AppKit
import SwiftUI
import XCTest

@testable import llmpilot

/// The popover's limit rows and its accounts list: every limit the daemon
/// lists gets a row, two accounts with one name are told apart by email,
/// and a rename goes to the daemon and comes back on screen. The real
/// MenuBarView is mounted (DoctorPanelHostingTests' pattern); with
/// `LLMPILOT_SHOT_DIR` set each render is also written to disk.
@MainActor
final class PopoverLimitsTests: XCTestCase {
    // Daemon-shaped states (internal/daemon State, as GET /v1/state sends
    // them). Two accounts that share a name, the second read days ago with
    // every limit reset since: its rows say "reset", never a figure.
    static let weeklyOnly = #"""
    {"accounts":[
      {"id":"acct-ali_outlook.example","label":"ali","email":"ali@outlook.example","pinned":false,
       "snapshot":{"as_of":"2026-12-04T14:11:37Z","buckets":[
         {"kind":"weekly_all","percent":70,"resets_at":"2026-12-08T12:00:00Z"},
         {"kind":"weekly_scoped","scope":"Fable","percent":72,"resets_at":"2026-12-08T12:00:00Z"}]},
       "lane":{"status":"now","word":"Now","figure":"Fable 72%","ready":false,"limits":[
         {"kind":"weekly_all","name":"Weekly","used":70,"figure":"70%","resets":"resets Tue 12:00"},
         {"kind":"weekly_scoped","scope":"Fable","name":"Fable","used":72,"figure":"72%","resets":"resets Tue 12:00"}]}},
      {"id":"acct-ali_gmail.example","label":"ali","email":"ali@gmail.example","pinned":false,"stale":true,
       "snapshot":{"as_of":"2026-12-01T21:13:30Z","buckets":[
         {"kind":"weekly_all","percent":54,"resets_at":"2026-12-02T19:00:00Z"},
         {"kind":"weekly_scoped","scope":"Fable","percent":94,"resets_at":"2026-12-02T19:00:00Z"}]},
       "lane":{"status":"stale","word":"as of 2 d ago","ready":false,"limits":[
         {"kind":"weekly_all","name":"Weekly","used":0,"figure":"reset","resets":"since Wed 19:00"},
         {"kind":"weekly_scoped","scope":"Fable","name":"Fable","used":0,"figure":"reset","resets":"since Wed 19:00"}]}}],
     "active_id":"acct-ali_outlook.example","stash":[],"license_status":"lifetime","as_of":"2026-12-04T14:12:15Z",
     "glance":{"state":"covered","account_id":"acct-ali_outlook.example","label":"ali","plan":"Ultra",
       "headline":"Lasts until tonight ≈ 20:00","line":"ali · fable 72% · resets Tue","spoken":"s",
       "icon":{"glyph":"ring","remaining":0.28},"autopilot":"on","as_of":"2026-12-04T14:11:37Z",
       "gauge":{"left":30,"of":"left this week","tone":"ok","resets":"Resets Tue 12:00 · in 4 days","kind":"weekly_all"}}}
    """#

    // Three accounts with 5-hour limits; the one in use runs out early.
    static let fiveHour = #"""
    {"accounts":[
      {"id":"acct-rin","label":"Work","email":"rin@studio.example","pinned":false,
       "lane":{"status":"now","word":"Now","figure":"86%","ready":false,"limits":[
         {"kind":"session","name":"5-hour","used":86,"figure":"86%","resets":"resets today 16:56"},
         {"kind":"weekly_all","name":"Weekly","used":37,"figure":"37%","resets":"resets Fri 09:00"},
         {"kind":"weekly_scoped","scope":"Fable","name":"Fable","used":41,"figure":"41%","resets":"resets Fri 09:00"}]}},
      {"id":"acct-theo","label":"Personal","email":"theo@mail.example","pinned":false,
       "lane":{"status":"ready","word":"Ready","figure":"7% used","ready":true,"limits":[
         {"kind":"session","name":"5-hour","used":7,"figure":"7%","resets":"resets today 19:10"},
         {"kind":"weekly_all","name":"Weekly","used":21,"figure":"21%","resets":"resets Sat 08:00"}]}},
      {"id":"acct-kai","label":"kai","email":"kai@mail.example","pinned":false,
       "lane":{"status":"resting","word":"Resting until 16:30","figure":"98%","ready":false,"limits":[
         {"kind":"session","name":"5-hour","used":98,"figure":"98%","resets":"resets today 16:30"},
         {"kind":"weekly_all","name":"Weekly","used":80,"figure":"80%","resets":"resets Wed 15:10"},
         {"kind":"weekly_scoped","scope":"Fable","name":"Fable","used":64,"figure":"64%","resets":"resets Wed 15:10"}]}}],
     "active_id":"acct-rin","stash":[],"as_of":"2026-11-02T15:10:00Z",
     "glance":{"state":"needs_you","account_id":"acct-rin","label":"Work","plan":"Max 5×",
       "headline":"Runs out in ≈ 40 min","line":"l","spoken":"s",
       "next":{"text":"Personal has 93% of its 5-hour limit","action":"switch","label":"Switch to Personal","target":"acct-theo"},
       "icon":{"glyph":"text","remaining":0.14,"text":"40m"},"autopilot":"free","as_of":"2026-11-02T15:10:00Z",
       "gauge":{"left":14,"of":"left in this 5-hour window","tone":"warn","resets":"Resets today 16:56 · in 1 h 46 min","kind":"session","stamp":"as of 8 min ago"}}}
    """#

    private func state(_ json: String) throws -> DaemonState {
        try DaemonDates.decoder().decode(DaemonState.self, from: Data(json.utf8))
    }

    private func model(_ api: StubAPI) async throws -> FleetViewModel {
        UserDefaults.standard.removeObject(forKey: "privacyMode")
        let model = FleetViewModel(api: api, autostart: false)
        let defaults = UserDefaults(suiteName: "PopoverLimitsTests")!
        defaults.removePersistentDomain(forName: "PopoverLimitsTests")
        model.defaults = defaults
        model.openWindow = { _ in }
        model.loginItems = FakeLoginItems()
        try await model.refresh()
        return model
    }

    /// Mounts the popover at its own size (and writes the shot, when asked).
    @discardableResult
    private func mount(_ fleet: FleetViewModel, name: String, pointed: String? = nil,
                       renaming: String? = nil) -> NSView?
    {
        let view = MenuBarView(model: fleet, spend: SpendModel(api: StubCockpitAPI()),
                               pointed: pointed, renaming: renaming)
            .background(Color(nsColor: NSColor(srgbRed: 0.137, green: 0.137, blue: 0.153, alpha: 1)))
            .preferredColorScheme(.dark)
        let window = Self.settle(view)
        window.appearance = NSAppearance(named: .darkAqua)
        defer { window.orderOut(nil) }
        guard let content = window.contentView else { XCTFail("no content view"); return nil }
        guard let rep = content.bitmapImageRepForCachingDisplay(in: content.bounds) else { XCTFail("no bitmap"); return nil }
        content.cacheDisplay(in: content.bounds, to: rep)
        XCTAssertGreaterThan(rep.pixelsHigh, 100, "\(name): the popover laid out to nothing")
        XCTAssertLessThanOrEqual(content.bounds.height, 640, "\(name): taller than the popover's cap")
        if let dir = ProcessInfo.processInfo.environment["LLMPILOT_SHOT_DIR"],
           let png = rep.representation(using: .png, properties: [:])
        {
            try? png.write(to: URL(fileURLWithPath: dir).appendingPathComponent("\(name).png"))
        }
        return content
    }

    // MARK: - decoding

    func testEveryLimitDecodesAsARow() throws {
        let s = try state(Self.fiveHour)
        let rows = try XCTUnwrap(s.accounts[0].lane?.limits)
        XCTAssertEqual(rows.map(\.name), ["5-hour", "Weekly", "Fable"])
        XCTAssertEqual(rows.map(\.figure), ["86%", "37%", "41%"])
        XCTAssertEqual(rows[0].resets, "resets today 16:56")
        XCTAssertEqual(Set(rows.map(\.id)).count, 3, "rows need distinct ids to list")
    }

    func testAnOlderDaemonWithoutLimitsStillDecodes() throws {
        let json = #"{"status":"now","word":"Now","ready":false}"#
        let lane = try JSONDecoder().decode(Lane.self, from: Data(json.utf8))
        XCTAssertNil(lane.limits)
    }

    func testTheVerdictMarksOnlyItsOwnLimit() throws {
        let s = try state(Self.fiveHour)
        let gauge = try XCTUnwrap(s.glance?.gauge)
        let rows = try XCTUnwrap(s.accounts[0].lane?.limits)
        XCTAssertEqual(rows.map { gauge.isAbout($0) }, [true, false, false])
        // A model's weekly limit and the all-models one share nothing.
        let fable = LaneLimit(kind: "weekly_scoped", scope: "Fable", name: "Fable", used: 1, figure: "1%")
        let week = GlanceGauge(left: 30, of: "", kind: "weekly_all")
        XCTAssertFalse(week.isAbout(fable))
    }

    func testARowPastItsResetIsSpokenWithoutAFigure() {
        let live = LaneLimit(kind: "weekly_all", name: "Weekly", used: 70, figure: "70%", resets: "resets Tue 12:00")
        let gone = LaneLimit(kind: "weekly_all", name: "Weekly", used: 0, figure: "reset", resets: "since Wed 19:00")
        XCTAssertEqual(LimitRow.spoken(live), "Weekly, 70% used, resets Tue 12:00")
        XCTAssertEqual(LimitRow.spoken(gone), "Weekly, reset, since Wed 19:00")
    }

    func testTheNameFieldCapsWhatTheRegistryCaps() {
        // 24 code points, the registry's count — not 24 visible characters.
        XCTAssertEqual(AccountNameField.clamped(String(repeating: "a", count: 30)).count, 24)
        XCTAssertEqual(AccountNameField.clamped("Work"), "Work")
        let decomposed = String(repeating: "e\u{301}", count: 20) // 20 characters, 40 code points
        XCTAssertEqual(AccountNameField.clamped(decomposed).unicodeScalars.count, 24)
    }

    // MARK: - names and emails

    func testTwoAccountsWithOneNameAreToldApartByEmail() async throws {
        let api = StubAPI()
        api.stateResult = .success(try state(Self.weeklyOnly))
        let fleet = try await model(api)
        XCTAssertEqual(fleet.accounts.map { fleet.displayName(for: $0) }, ["ali", "ali"])
        XCTAssertEqual(fleet.accounts.map { fleet.emailLine(for: $0) },
                       ["ali@outlook.example", "ali@gmail.example"])
    }

    func testHidingEmailsHidesTheEmailLine() async throws {
        let api = StubAPI()
        api.stateResult = .success(try state(Self.weeklyOnly))
        let fleet = try await model(api)
        fleet.privacyMode = true
        defer { fleet.privacyMode = false }
        XCTAssertEqual(fleet.accounts.map { fleet.emailLine(for: $0) }, [nil, nil])
    }

    func testAnAccountNamedByItsEmailShowsItOnce() async throws {
        let api = StubAPI()
        var s = try state(Self.weeklyOnly)
        s.accounts[0].label = s.accounts[0].email
        api.stateResult = .success(s)
        let fleet = try await model(api)
        XCTAssertNil(fleet.emailLine(for: fleet.accounts[0]))
    }

    // MARK: - rename

    func testRenameGoesToTheDaemonAndComesBack() async throws {
        let api = StubAPI()
        let before = try state(Self.weeklyOnly)
        api.stateResult = .success(before)
        var after = before
        after.accounts[1].label = "Personal"
        api.stateAfterRename = after
        let fleet = try await model(api)

        await fleet.rename("acct-ali_gmail.example", to: "Personal")

        XCTAssertEqual(api.renames.map(\.id), ["acct-ali_gmail.example"])
        XCTAssertEqual(api.renames.map(\.label), ["Personal"])
        XCTAssertEqual(fleet.accounts.map { fleet.displayName(for: $0) }, ["ali", "Personal"])
        XCTAssertEqual(fleet.emailLine(for: fleet.accounts[1]), "ali@gmail.example",
                       "the email stays under a renamed account")
        XCTAssertNil(fleet.lastError)
    }

    func testARefusedRenameSaysWhyAndKeepsTheName() async throws {
        let api = StubAPI()
        api.stateResult = .success(try state(Self.weeklyOnly))
        api.renameResult = .failure(DaemonError.http(400, "That name is too long. Keep it to 40 characters or fewer."))
        let fleet = try await model(api)

        await fleet.rename("acct-ali_gmail.example", to: String(repeating: "a", count: 60))

        XCTAssertEqual(fleet.lastError, "That name is too long. Keep it to 40 characters or fewer.")
        XCTAssertEqual(fleet.accounts.map(\.label), ["ali", "ali"])
    }

    /// The row's field is there on the current name; text put into it and
    /// a Return send the new name to the daemon. (Driven through the field
    /// editor — the popover's own key handlers aren't part of this.)
    func testTypingANameAndPressingReturnRenames() async throws {
        let api = StubAPI()
        api.stateResult = .success(try state(Self.weeklyOnly))
        let fleet = try await model(api)
        let view = MenuBarView(model: fleet, spend: SpendModel(api: StubCockpitAPI()),
                               renaming: "acct-ali_gmail.example")
        let window = AXTestSupport.host(view, size: NSSize(width: 340, height: 420))
        defer { window.orderOut(nil) }
        let field = try XCTUnwrap(Self.textField(in: window.contentView), "no name field on the row being renamed")
        XCTAssertEqual(field.stringValue, "ali", "the field starts on the current name")

        XCTAssertTrue(window.makeFirstResponder(field))
        let editor = try XCTUnwrap(field.currentEditor() as? NSTextView)
        editor.selectAll(nil)
        editor.insertText("Personal", replacementRange: editor.selectedRange())
        editor.doCommand(by: #selector(NSResponder.insertNewline(_:)))

        for _ in 0..<50 where api.renames.isEmpty { try await Task.sleep(nanoseconds: 20_000_000) }
        XCTAssertEqual(api.renames.map(\.id), ["acct-ali_gmail.example"])
        XCTAssertEqual(api.renames.map(\.label), ["Personal"])
    }

    /// Return on an unchanged name sends nothing.
    func testReturnOnTheSameNameSendsNothing() async throws {
        let api = StubAPI()
        api.stateResult = .success(try state(Self.weeklyOnly))
        let fleet = try await model(api)
        let view = MenuBarView(model: fleet, spend: SpendModel(api: StubCockpitAPI()),
                               renaming: "acct-ali_gmail.example")
        let window = AXTestSupport.host(view, size: NSSize(width: 340, height: 420))
        defer { window.orderOut(nil) }
        let field = try XCTUnwrap(Self.textField(in: window.contentView))
        XCTAssertTrue(window.makeFirstResponder(field))
        let editor = try XCTUnwrap(field.currentEditor() as? NSTextView)
        editor.doCommand(by: #selector(NSResponder.insertNewline(_:)))
        try await Task.sleep(nanoseconds: 200_000_000)
        XCTAssertTrue(api.renames.isEmpty)
        XCTAssertNil(Self.textField(in: window.contentView), "the field closes on Return")
    }

    /// With names hidden there is nothing to rename: no field, whatever
    /// the popover was asked to open on.
    func testHidingNamesLeavesNoNameField() async throws {
        let api = StubAPI()
        api.stateResult = .success(try state(Self.weeklyOnly))
        let fleet = try await model(api)
        fleet.privacyMode = true
        defer { fleet.privacyMode = false }
        let view = MenuBarView(model: fleet, spend: SpendModel(api: StubCockpitAPI()),
                               renaming: "acct-ali_gmail.example")
        let window = AXTestSupport.host(view, size: NSSize(width: 340, height: 420))
        defer { window.orderOut(nil) }
        XCTAssertNil(Self.textField(in: window.contentView))
    }

    /// Hosts the popover, gives it a few turns of the run loop (the list
    /// measures itself and may switch to a scroller), then fits the window
    /// to what it settled on.
    private static func settle<V: View>(_ view: V) -> NSWindow {
        let window = AXTestSupport.host(view, size: NSSize(width: 340, height: 900))
        guard let content = window.contentView else { return window }
        for _ in 0..<10 {
            content.layoutSubtreeIfNeeded()
            RunLoop.current.run(until: Date().addingTimeInterval(0.02))
        }
        window.setContentSize(NSSize(width: 340, height: content.fittingSize.height))
        content.layoutSubtreeIfNeeded()
        return window
    }

    private static func scrollView(in view: NSView?) -> NSScrollView? {
        guard let view else { return nil }
        if let scroll = view as? NSScrollView { return scroll }
        for sub in view.subviews {
            if let found = scrollView(in: sub) { return found }
        }
        return nil
    }

    private static func textField(in view: NSView?) -> NSTextField? {
        guard let view else { return nil }
        if let field = view as? NSTextField, field.isEditable { return field }
        for sub in view.subviews {
            if let found = textField(in: sub) { return found }
        }
        return nil
    }

    // MARK: - render

    /// The menu bar window (MenuBarExtra's .window style) takes the
    /// SMALLEST height the view accepts — measured on a real Mac, it matched
    /// a zero-height proposal to the point (35 pt, the footer). A list that
    /// can shrink in that measure opens as an empty window with only the
    /// footer showing; the whole list must hold its height there.
    func testThePopoverHoldsItsHeightWhenTheMenuBarSizesIt() async throws {
        for (name, json) in [("weekly-only", Self.weeklyOnly), ("five-hour", Self.fiveHour)] {
            let api = StubAPI()
            api.stateResult = .success(try state(json))
            let fleet = try await model(api)
            let view = MenuBarView(model: fleet, spend: SpendModel(api: StubCockpitAPI()))
            let smallest = NSHostingController(rootView: view).sizeThatFits(in: NSSize(width: 340, height: 0)).height
            let whole = NSHostingView(rootView: view).fittingSize.height
            XCTAssertGreaterThan(smallest, 200, "\(name): the window would open with only its footer")
            XCTAssertEqual(smallest, whole, accuracy: 1, "\(name): the menu bar would cut the list short")
        }
    }

    func testWeeklyOnlyPopoverRenders() async throws {
        let api = StubAPI()
        api.stateResult = .success(try state(Self.weeklyOnly))
        mount(try await model(api), name: "popover-weekly-only")
    }

    func testFiveHourPopoverRenders() async throws {
        let api = StubAPI()
        api.stateResult = .success(try state(Self.fiveHour))
        mount(try await model(api), name: "popover-five-hour")
    }

    /// Five accounts with three limits each is more than the popover's
    /// height: it must stay within its cap (the list scrolls) and keep the
    /// footer on screen.
    func testACrowdedPopoverStaysWithinItsCap() async throws {
        var s = try state(Self.fiveHour)
        let template = s.accounts[2]
        for i in 0..<3 {
            var extra = template
            extra.id = "acct-extra-\(i)"
            extra.label = "extra \(i)"
            extra.email = "extra\(i)@mail.example"
            s.accounts.append(extra)
        }
        let api = StubAPI()
        api.stateResult = .success(s)
        let fleet = try await model(api)
        mount(fleet, name: "popover-crowded")
        // The cap is kept by scrolling, not by squeezing or cutting rows, and
        // the scroller holds the cap's height: one with no height of its own
        // shrinks to nothing in the menu bar's window.
        let crowded = Self.settle(MenuBarView(model: fleet, spend: SpendModel(api: StubCockpitAPI())))
        defer { crowded.orderOut(nil) }
        let scroller = try XCTUnwrap(Self.scrollView(in: crowded.contentView), "a crowded list must scroll")
        XCTAssertEqual(scroller.frame.height, MenuBarView.listCap, accuracy: 1)

        api.stateResult = .success(try state(Self.weeklyOnly))
        try await fleet.refresh()
        let roomy = Self.settle(MenuBarView(model: fleet, spend: SpendModel(api: StubCockpitAPI())))
        defer { roomy.orderOut(nil) }
        XCTAssertNil(Self.scrollView(in: roomy.contentView), "a list that fits must not sit in a scroller")
    }

    /// The cockpit's Today header draws the same rows as the popover.
    func testTodayHeaderRendersTheSameRows() async throws {
        let api = StubAPI()
        let s = try state(Self.fiveHour)
        api.stateResult = .success(s)
        let fleet = try await model(api)
        let view = TodayHeader(fleet: fleet, glance: try XCTUnwrap(fleet.glance), accounts: fleet.accounts)
            .padding(16)
            .frame(width: 1000)
            .background(Color(nsColor: NSColor(srgbRed: 0.11, green: 0.11, blue: 0.12, alpha: 1)))
            .preferredColorScheme(.dark)
        let fit = NSHostingView(rootView: view).fittingSize
        let window = AXTestSupport.host(view, size: fit)
        window.appearance = NSAppearance(named: .darkAqua)
        defer { window.orderOut(nil) }
        let content = try XCTUnwrap(window.contentView)
        content.layoutSubtreeIfNeeded()
        let rep = try XCTUnwrap(content.bitmapImageRepForCachingDisplay(in: content.bounds))
        content.cacheDisplay(in: content.bounds, to: rep)
        XCTAssertGreaterThan(rep.pixelsHigh, 100)
        if let dir = ProcessInfo.processInfo.environment["LLMPILOT_SHOT_DIR"],
           let png = rep.representation(using: .png, properties: [:])
        {
            try? png.write(to: URL(fileURLWithPath: dir).appendingPathComponent("today-header.png"))
        }
    }

    func testPointedRowRenders() async throws {
        let api = StubAPI()
        api.stateResult = .success(try state(Self.fiveHour))
        mount(try await model(api), name: "popover-row-pointed", pointed: "acct-theo")
    }

    func testRenamingARowRenders() async throws {
        let api = StubAPI()
        api.stateResult = .success(try state(Self.weeklyOnly))
        mount(try await model(api), name: "popover-renaming", renaming: "acct-ali_gmail.example")
    }
}
