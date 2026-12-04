import Foundation

/// "Tokens per 1% of a limit" (design v2): llmpilot is the only tool that
/// sees both Anthropic's percentages (the daemon's week ledger) and the
/// local token logs (analytics), so it can tell you when the same work
/// starts costing more of a limit — Anthropic tightening limits quietly.
///
/// This week's ratio is compared with the median of the weeks before it.
/// Without at least one earlier full week there is no normal to compare
/// with, and the card says it's still learning instead of guessing.
enum LimitDetector {
    struct Reading: Equatable {
        /// Tokens per 1% this week, rounded to the nearest thousand.
        var perPercent: Int?
        /// The caption under the figure.
        var verdict: String
        /// Tighter (≤ −15%) or looser (≥ +15%) than normal — the one case
        /// that earns colour.
        var changed: Bool
    }

    /// The share of a week that must be measured before a ratio counts.
    static let minPoints = 5.0

    /// Work tokens: what a request costs, not the discounted cache reads.
    static func work(_ t: AnalyticsTokens) -> Double {
        Double(t.input + t.output + t.cacheCreation)
    }

    static func reading(cells: [AnalyticsCell], dailyPoints: [String: Double], today: Date,
                        calendar: Calendar = .current) -> Reading
    {
        let fmt = DateFormatter()
        fmt.calendar = calendar
        fmt.timeZone = calendar.timeZone
        fmt.locale = Locale(identifier: "en_US_POSIX")
        fmt.dateFormat = "yyyy-MM-dd"
        var tokensByDay: [String: Double] = [:]
        for c in cells { tokensByDay[c.day, default: 0] += work(c.tokens) }

        func ratio(weekBack w: Int) -> Double? {
            var tokens = 0.0, points = 0.0
            for i in 0..<7 {
                guard let d = calendar.date(byAdding: .day, value: -(w * 7 + i), to: today) else { continue }
                let key = fmt.string(from: d)
                // Only days llmpilot measured both sides of.
                guard let p = dailyPoints[key], p > 0 else { continue }
                tokens += tokensByDay[key] ?? 0
                points += p
            }
            guard points >= minPoints, tokens > 0 else { return nil }
            return tokens / points
        }

        guard let now = ratio(weekBack: 0) else {
            return Reading(perPercent: nil, verdict: "Shows once llmpilot has measured a few days of use", changed: false)
        }
        let per = Int((now / 1000).rounded()) * 1000
        let earlier = (1...4).compactMap { ratio(weekBack: $0) }.sorted()
        guard !earlier.isEmpty else {
            return Reading(perPercent: per, verdict: "Learning your normal — it compares from next week", changed: false)
        }
        let base = earlier[earlier.count / 2]
        let change = now / base - 1
        let pctChange = Int((abs(change) * 100 / 5).rounded()) * 5
        switch change {
        case ...(-0.15):
            return Reading(perPercent: per, verdict: "Limits look ≈ \(pctChange)% tighter than your last weeks", changed: true)
        case 0.15...:
            return Reading(perPercent: per, verdict: "Limits look ≈ \(pctChange)% looser than your last weeks", changed: true)
        default:
            return Reading(perPercent: per, verdict: "Normal for you", changed: false)
        }
    }
}
