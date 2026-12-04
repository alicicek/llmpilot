import XCTest
@testable import llmpilot

final class LimitDetectorTests: XCTestCase {
    private var cal: Calendar = {
        var c = Calendar(identifier: .gregorian)
        c.timeZone = TimeZone(identifier: "UTC")!
        return c
    }()

    private func day(_ back: Int) -> String {
        let d = cal.date(byAdding: .day, value: -back, to: today)!
        let f = DateFormatter()
        f.calendar = cal
        f.timeZone = cal.timeZone
        f.dateFormat = "yyyy-MM-dd"
        return f.string(from: d)
    }

    private let today = Date(timeIntervalSince1970: 1_793_635_800) // 2026-11-02

    private func cell(_ day: String, _ tokens: Int64) -> AnalyticsCell {
        AnalyticsCell(accountID: "", project: "p", model: "m", day: day, messages: 1,
                      tokens: AnalyticsTokens(input: tokens, output: 0, cacheCreation: 0, cacheRead: 999_999))
    }

    func testNormalTighterAndLearning() {
        var cells: [AnalyticsCell] = []
        var points: [String: Double] = [:]
        // Two weeks back: 40k tokens per point. This week: same → normal.
        for back in 0..<14 {
            cells.append(cell(day(back), 400_000))
            points[day(back)] = 10
        }
        var r = LimitDetector.reading(cells: cells, dailyPoints: points, today: today, calendar: cal)
        XCTAssertEqual(r.perPercent, 40_000)
        XCTAssertEqual(r.verdict, "Normal for you")
        XCTAssertFalse(r.changed)

        // This week the same tokens cost 13 points a day → ≈ 25% tighter.
        for back in 0..<7 { points[day(back)] = 13 }
        r = LimitDetector.reading(cells: cells, dailyPoints: points, today: today, calendar: cal)
        XCTAssertTrue(r.changed)
        XCTAssertEqual(r.verdict, "Limits look ≈ 25% tighter than your last weeks")

        // Only this week measured: no normal yet.
        let thisWeek = points.filter { k, _ in (0..<7).map(day).contains(k) }
        r = LimitDetector.reading(cells: cells, dailyPoints: thisWeek, today: today, calendar: cal)
        XCTAssertEqual(r.verdict, "Learning your normal — it compares from next week")

        // Nothing measured: says so, never a figure.
        r = LimitDetector.reading(cells: cells, dailyPoints: [:], today: today, calendar: cal)
        XCTAssertNil(r.perPercent)
    }

    func testCacheReadsDoNotCount() {
        XCTAssertEqual(LimitDetector.work(AnalyticsTokens(input: 1, output: 2, cacheCreation: 3, cacheRead: 1000)), 6)
    }
}
