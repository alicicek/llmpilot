import XCTest
@testable import llmpilot

/// The glance wire shape decodes, and the icon ladder follows the state —
/// shape first, so it reads in greyscale (design v2).
final class GlanceTests: XCTestCase {
    private func glance(_ state: String, glyph: String, remaining: Double = 0.6, text: String? = nil,
                        extra: String = "") throws -> Glance {
        let textField = text.map { #","text":"\#($0)""# } ?? ""
        let json = """
        {"state":"\(state)","headline":"h","line":"l","spoken":"llmpilot, rin, covered",
         "icon":{"glyph":"\(glyph)","remaining":\(remaining)\(textField)},
         "autopilot":"on","as_of":"2026-11-02T15:10:00Z"\(extra)}
        """
        return try DaemonDates.decoder().decode(Glance.self, from: Data(json.utf8))
    }

    func testDecodesTheWholeAnswer() throws {
        let g = try glance("handoff", glyph: "handoff", extra: """
        ,"next":{"text":"→ theo at ≈ 15:35","action":"hold","label":"Hold"},
         "switch":{"from":"rin","to":"theo","at":"2026-11-02T15:35:00Z"},
         "binding":{"kind":"session","name":"5-hour limit","percent":80,"projected":100,"resets_at":"2026-11-02T16:56:00Z"},
         "recent":{"from":"a","to":"b","at":"2026-11-02T15:00:00Z","why":"w","back_until":"2026-11-02T15:10:00Z"},
         "fresh":false,"some_future_field":1
        """)
        XCTAssertEqual(g.state, .handoff)
        XCTAssertEqual(g.next?.action, "hold")
        XCTAssertEqual(g.switchPlan?.to, "theo")
        XCTAssertEqual(g.binding?.projected, 100)
        XCTAssertEqual(g.recent?.why, "w")
    }

    func testUnknownStateDecodesInsteadOfKillingTheFleet() throws {
        XCTAssertEqual(try glance("something_new", glyph: "ring").state, .unknown)
    }

    func testIconLadder() throws {
        let covered = MenuBarLook(glance: try glance("covered", glyph: "ring"), live: true, hasAccounts: true)
        XCTAssertEqual(covered.glyph, .ring)
        XCTAssertNil(covered.text)
        XCTAssertFalse(covered.drained)
        XCTAssertEqual(covered.spoken, "llmpilot, rin, covered")

        XCTAssertEqual(MenuBarLook(glance: try glance("handoff", glyph: "handoff"), live: true, hasAccounts: true).glyph, .handoff)

        let needs = MenuBarLook(glance: try glance("needs_you", glyph: "text", text: "40m"), live: true, hasAccounts: true)
        XCTAssertEqual(needs.glyph, .ring)
        XCTAssertEqual(needs.text, "40m")

        let stopped = MenuBarLook(glance: try glance("stopped", glyph: "text", text: "16:56"), live: true, hasAccounts: true)
        XCTAssertEqual(stopped.glyph, .stopped)
        XCTAssertEqual(stopped.text, "16:56")

        XCTAssertEqual(MenuBarLook(glance: try glance("covered", glyph: "paused"), live: true, hasAccounts: true).glyph, .paused)
        XCTAssertTrue(MenuBarLook(glance: try glance("not_watching", glyph: "drained"), live: true, hasAccounts: true).drained)

        let down = MenuBarLook(glance: try glance("covered", glyph: "ring"), live: false, hasAccounts: true)
        XCTAssertTrue(down.drained, "no live connection: the icon can't vouch for anything")
        XCTAssertEqual(down.spoken, "llmpilot, not watching")
    }

    func testIconTextNeverWiderThanSeven() throws {
        let look = MenuBarLook(glance: try glance("needs_you", glyph: "text", text: "1h20m-and-more"), live: true, hasAccounts: true)
        XCTAssertLessThanOrEqual(look.text?.count ?? 0, 7)
    }

    func testPauseUntilTomorrowNine() {
        var cal = Calendar(identifier: .gregorian)
        cal.timeZone = TimeZone(identifier: "Europe/London")!
        let now = cal.date(from: DateComponents(year: 2026, month: 11, day: 2, hour: 15, minute: 10))!
        let nine = MenuBarView.tomorrowNine(now: now, calendar: cal)
        XCTAssertEqual(cal.dateComponents([.day, .hour, .minute], from: nine), DateComponents(day: 3, hour: 9, minute: 0))
    }
}

final class MenuBarPresenceTests: XCTestCase {
    func testHiddenJudgement() {
        let shown = NSRect(x: 1200, y: 1000, width: 30, height: 24)
        let underNotch = NSRect(x: 740, y: 1000, width: 30, height: 24)
        let gap: ClosedRange<CGFloat> = 700...820
        XCTAssertFalse(MenuBarPresence.hidden(windowFrames: [shown], visible: [true], notchGap: gap))
        XCTAssertTrue(MenuBarPresence.hidden(windowFrames: [underNotch], visible: [true], notchGap: gap))
        XCTAssertTrue(MenuBarPresence.hidden(windowFrames: [shown], visible: [false], notchGap: gap))
        XCTAssertTrue(MenuBarPresence.hidden(windowFrames: [], visible: [], notchGap: nil), "no status item at all")
        XCTAssertFalse(MenuBarPresence.hidden(windowFrames: [underNotch], visible: [true], notchGap: nil), "no notch")
    }
}

final class GlancePrivacyTests: XCTestCase {
    private func glance() throws -> Glance {
        let json = #"{"state":"handoff","label":"rin","headline":"Covered","detail":"86% used","line":"rin → theo ≈ 15:35","spoken":"llmpilot, rin, covered","icon":{"glyph":"handoff","remaining":0.2},"autopilot":"on","as_of":"2026-11-02T15:10:00Z","next":{"text":"→ theo at ≈ 15:35 · rin is ≈ 40 min from its limit","action":"hold","label":"Hold"}}"#
        return try DaemonDates.decoder().decode(Glance.self, from: Data(json.utf8))
    }

    /// Hide Email Addresses reaches the answer, not just the rows (review
    /// P2) — whole words only.
    func testRedactsWholeNamesOnly() throws {
        let g = try glance().redacting(["rin": "Account 1", "theo": "Account 2"])
        XCTAssertEqual(g.label, "Account 1")
        XCTAssertEqual(g.next?.text, "→ Account 2 at ≈ 15:35 · Account 1 is ≈ 40 min from its limit")
        XCTAssertEqual(g.line, "Account 1 → Account 2 ≈ 15:35")
        XCTAssertEqual(g.spoken, "llmpilot, Account 1, covered")
        // "rin" inside another word is left alone.
        let partial = try glance().redacting(["over": "Account 9"])
        XCTAssertEqual(partial.headline, "Covered")
    }
}

@MainActor
final class NoticeActionRoutingTests: XCTestCase {
    /// A notification's Switch Back names its own switch, so an older
    /// notice can't undo a newer one (review P3).
    func testSwitchBackCarriesItsTarget() async throws {
        let api = StubAPI()
        api.stateResult = .success(Fixtures.twoAccounts())
        let model = FleetViewModel(api: api, autostart: false)
        model.openWindow = { _ in }
        model.loginItems = FakeLoginItems()
        model.handleNoticeAction("switch_back", target: "acct-a")
        for _ in 0..<50 where api.autopilotActions.isEmpty { try await Task.sleep(nanoseconds: 10_000_000) }
        XCTAssertEqual(api.autopilotActions, [.switchBack(to: "acct-a")])
    }
}
