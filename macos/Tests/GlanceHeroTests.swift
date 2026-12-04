import XCTest
@testable import llmpilot

/// Design v3's popover top: the daemon's gauge decodes as written, the big
/// number never overstates, and the money row's arithmetic holds.
final class GlanceHeroTests: XCTestCase {
    /// Verbatim from the daemon (internal/daemon fixtures, needs_you).
    static let needsYou = #"""
    {"state":"needs_you","label":"rin","headline":"Runs out in ≈ 40 min","line":"rin · wall ≈ 15:50 · theo ready","spoken":"llmpilot, rin, runs out in about 40 min","icon":{"glyph":"text","remaining":0.2,"text":"40m"},"autopilot":"unavailable","as_of":"2026-11-02T15:10:00Z","gauge":{"left":20,"of":"left in this 5-hour window","tone":"warn","resets":"Resets today 16:56 · in 1 h 50 min"}}
    """#

    func testDecodesTheDaemonsGauge() throws {
        let g = try DaemonDates.decoder().decode(Glance.self, from: Data(Self.needsYou.utf8))
        let gauge = try XCTUnwrap(g.gauge)
        XCTAssertEqual(gauge.left, 20)
        XCTAssertEqual(gauge.of, "left in this 5-hour window")
        XCTAssertEqual(gauge.tone, "warn")
        XCTAssertEqual(gauge.resets, "Resets today 16:56 · in 1\u{00A0}h 50\u{00A0}min")
    }

    func testNotWatchingHasNoGauge() throws {
        let json = #"{"state":"not_watching","headline":"Not watching","line":"l","spoken":"s","icon":{"glyph":"drained","remaining":0},"autopilot":"on","as_of":"2026-11-02T15:10:00Z"}"#
        let g = try DaemonDates.decoder().decode(Glance.self, from: Data(json.utf8))
        XCTAssertNil(g.gauge)
    }

    func testBigNumberRoundsDownAndClamps() {
        XCTAssertEqual(GlanceHero.percent(13), "13%")
        XCTAssertEqual(GlanceHero.percent(12.6), "12%", "never promise a point that isn't there")
        XCTAssertEqual(GlanceHero.percent(-3), "0%")
        XCTAssertEqual(GlanceHero.percent(140), "100%")
    }

    func testToneColoursOnlyCarryMeaning() {
        XCTAssertNotNil(gaugeTint("ok"))
        XCTAssertNotNil(gaugeTint("warn"))
        XCTAssertNotNil(gaugeTint("info"))
        XCTAssertNil(gaugeTint(nil), "no verdict yet: no colour")
        XCTAssertNil(gaugeTint("something-new"))
    }

    // MARK: - money row

    private func analytics(_ cells: [(day: String, model: String, out: Int64)], plans: [String: Double]) -> AnalyticsResponse {
        let cellJSON = cells.map {
            #"{"account_id":"a","project":"p","model":"\#($0.model)","day":"\#($0.day)","messages":1,"tokens":{"input":0,"output":\#($0.out),"cache_creation":0,"cache_read":0}}"#
        }.joined(separator: ",")
        let planJSON = plans.map { #""\#($0.key)":\#($0.value)"# }.joined(separator: ",")
        let json = #"{"cells":[\#(cellJSON)],"hour_weekday":[],"files_total":1,"files_parsed":1,"files_reused":0,"as_of":"2026-11-03T12:00:00Z","plan_cost_monthly":{\#(planJSON)}}"#
        return try! DaemonDates.decoder().decode(AnalyticsResponse.self, from: Data(json.utf8))
    }

    func testFiguresSplitTodayFromTheWeekAndCompareToThePlan() {
        // Opus output is $25 per million: 2M today = $50, 4M earlier = $100.
        let a = analytics([("2026-11-03", "claude-opus-5", 2_000_000), ("2026-11-01", "claude-opus-5", 4_000_000)],
                          plans: ["a": 200])
        let now = DaemonDates.parseRFC3339("2026-11-03T12:00:00Z")!
        let f = SpendModel.figures(a, now: now)
        XCTAssertEqual(f.today, 50, accuracy: 0.001)
        XCTAssertEqual(f.week, 150, accuracy: 0.001)
        // $200 a month is $46.67 a week: 150 / 46.67 ≈ 3.2×.
        XCTAssertEqual(f.multiple ?? 0, 150 / (200 * 7 / 30), accuracy: 0.001)
        XCTAssertEqual(SpendModel.multipleLine(f), "3.2× your plan")
    }

    func testNoPlanPriceMeansNoMultiple() {
        let a = analytics([("2026-11-03", "claude-opus-5", 1_000_000)], plans: [:])
        let f = SpendModel.figures(a, now: DaemonDates.parseRFC3339("2026-11-03T12:00:00Z")!)
        XCTAssertNil(f.multiple)
        XCTAssertNil(SpendModel.multipleLine(f))
    }

    func testUnderOneTimesSaysNothing() {
        let f = SpendModel.Figures(today: 1, week: 10, multiple: 0.4, plans: 1)
        XCTAssertNil(SpendModel.multipleLine(f), "under 1× reads as a complaint, not a glance")
        XCTAssertEqual(SpendModel.multipleLine(.init(today: 0, week: 0, multiple: 24.4, plans: 3)), "24× your plans")
    }

    func testDollarsAreWholeAndGrouped() {
        XCTAssertEqual(SpendModel.dollars(196.4), "$196")
        XCTAssertEqual(SpendModel.dollars(5189.6), "$5,190")
        XCTAssertEqual(SpendModel.dollars(167_710), "$168k")
    }

    func testTodayIsTheUTCDayLikeHistory() {
        XCTAssertEqual(SpendModel.utcDay(DaemonDates.parseRFC3339("2026-11-03T23:30:00Z")!), "2026-11-03")
        XCTAssertEqual(SpendModel.utcDay(DaemonDates.parseRFC3339("2026-11-04T00:10:00Z")!), "2026-11-04")
    }

    @MainActor
    func testRefreshIsThrottled() async {
        let api = StubCockpitAPI()
        api.analyticsResult = .success(analytics([("2026-11-03", "claude-opus-5", 1_000_000)], plans: ["a": 100]))
        let m = SpendModel(api: api)
        // A fixed clock: the figures keep only the 7 days up to "now", so
        // the real date would drop these rows a week after they were written.
        let t0 = DaemonDates.parseRFC3339("2026-11-03T12:00:00Z")!
        await m.refresh(now: t0)
        XCTAssertEqual(m.figures?.week ?? 0, 25, accuracy: 0.001)
        api.analyticsResult = .success(analytics([("2026-11-03", "claude-opus-5", 2_000_000)], plans: ["a": 100]))
        await m.refresh(now: t0.addingTimeInterval(60))
        XCTAssertEqual(m.figures?.week ?? 0, 25, accuracy: 0.001, "a minute later: still the kept figures")
        await m.refresh(now: t0.addingTimeInterval(SpendModel.refreshEvery + 1))
        XCTAssertEqual(m.figures?.week ?? 0, 50, accuracy: 0.001, "past the interval: fresh figures")
    }

    // MARK: - extra usage

    private func account(_ id: String, _ spend: CreditSpend?) -> AccountState {
        AccountState(id: id, label: id, email: id + "@x.dev", pinned: false, snapshot: nil, tokenNote: nil, stale: nil, spend: spend)
    }

    func testExtraUsageShowsOnlyWhenCreditsAreOn() {
        XCTAssertNil(CreditSpend.total([account("a", nil)]), "never read: nothing shown")
        XCTAssertNil(CreditSpend.total([account("a", .init(enabled: false, used: 0, limit: nil, currency: "GBP"))]),
                     "credits off: hitting the limit costs nothing, so no tile")
        let one = CreditSpend.total([account("a", .init(enabled: true, used: 0, limit: nil, currency: "GBP"))])
        XCTAssertEqual(one?.formatted, "£0")
    }

    func testExtraUsageAddsUpOneCurrencyOnly() {
        let both = CreditSpend.total([
            account("a", .init(enabled: true, used: 4.2, limit: 50, currency: "GBP")),
            account("b", .init(enabled: true, used: 1, limit: nil, currency: "GBP")),
            account("c", .init(enabled: false, used: 99, limit: nil, currency: "GBP")),
        ])
        XCTAssertEqual(both?.used ?? 0, 5.2, accuracy: 0.0001, "only enabled accounts count")
        XCTAssertEqual(both?.formatted, "£5.20")
        XCTAssertNil(CreditSpend.total([
            account("a", .init(enabled: true, used: 4, limit: nil, currency: "GBP")),
            account("b", .init(enabled: true, used: 1, limit: nil, currency: "USD")),
        ]), "pounds plus dollars is not a number")
    }

    func testDecodesSpendFromState() throws {
        let json = #"{"id":"a","label":"a","email":"a@x","pinned":false,"spend":{"enabled":true,"used":4.2,"limit":50,"currency":"GBP"}}"#
        let a = try DaemonDates.decoder().decode(AccountState.self, from: Data(json.utf8))
        XCTAssertEqual(a.spend, CreditSpend(enabled: true, used: 4.2, limit: 50, currency: "GBP"))
    }

    // MARK: - review fixes

    func testSevenDaysMeansSevenDays() {
        // The daemon's days=7 runs from today−7; History and the row trim
        // to today−6 … today, and drop undated rows.
        let a = analytics([("2026-11-03", "claude-opus-5", 1_000_000),
                           ("2026-10-28", "claude-opus-5", 1_000_000),  // today−6: in
                           ("2026-10-27", "claude-opus-5", 4_000_000),  // today−7: out
                           ("unknown", "claude-opus-5", 4_000_000)],
                          plans: [:])
        let f = SpendModel.figures(a, now: DaemonDates.parseRFC3339("2026-11-03T12:00:00Z")!)
        XCTAssertEqual(f.week, 50, accuracy: 0.001)
    }

    @MainActor
    func testAFailedLoadRetriesOnTheNextOpen() async {
        let api = StubCockpitAPI()
        api.analyticsResult = .failure(DaemonError.down)
        let m = SpendModel(api: api)
        let t0 = Date()
        await m.refresh(now: t0)
        XCTAssertNil(m.figures)
        api.analyticsResult = .success(analytics([("2026-11-03", "claude-opus-5", 1_000_000)], plans: [:]))
        await m.refresh(now: t0.addingTimeInterval(30))
        XCTAssertNotNil(m.figures, "a failure must not start the five-minute wait")
    }

    func testDaemonConnectionHasNoCache() {
        XCTAssertNil(DaemonSession.shared.configuration.urlCache,
                     "a cached /v1/state body would put names and spend on disk")
    }
}
