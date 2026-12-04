import Foundation

/// The popover's money row: what your Claude use is worth at API list
/// prices today and over the last 7 days, and that week against what your
/// plans cost. Read from the daemon's analytics (your local Claude Code
/// logs) — the same figures and pricing the cockpit's History uses.
@MainActor
final class SpendModel: ObservableObject {
    struct Figures: Equatable {
        /// Today's worth, USD at API list prices (UTC day, like History).
        var today: Double
        /// The last 7 days (today included).
        var week: Double
        /// `week` over the plans' cost for those 7 days; nil when no plan
        /// price is known.
        var multiple: Double?
        /// More than one plan is in the multiple ("your plans").
        var plans: Int
    }

    @Published private(set) var figures: Figures?

    private let api: CockpitDaemonAPI
    private let cache: AnalyticsDiskCache?
    private var lastLoad: Date?
    /// The logs change a little per message; a popover opened twice a
    /// minute doesn't need a fresh index each time.
    static let refreshEvery: TimeInterval = 5 * 60

    init(api: CockpitDaemonAPI, cache: AnalyticsDiskCache? = nil) {
        self.api = api
        self.cache = cache
        if let kept = cache?.load()[7] {
            figures = Self.figures(kept, now: Date())
        }
    }

    func refresh(now: Date = Date(), force: Bool = false) async {
        if !force, let last = lastLoad, now.timeIntervalSince(last) < Self.refreshEvery { return }
        // A failed load (the daemon starting, a first scan still running)
        // tries again on the next open, not five minutes later.
        guard let fresh = try? await api.analytics(days: 7) else { return }
        lastLoad = now
        figures = Self.figures(fresh, now: now)
        if let cache {
            var all = cache.load()
            all[7] = fresh
            cache.save(all)
        }
    }

    /// Pure: the row's figures from one 7-day analytics response.
    nonisolated static func figures(_ a: AnalyticsResponse, now: Date) -> Figures {
        let today = utcDay(now)
        // Exactly 7 days, today included — the daemon's range runs a day
        // wider (and keeps undated rows), so trim it the way History does.
        let from = utcDay(now.addingTimeInterval(-6 * 86_400))
        let days = a.cells.filter { $0.day >= from && $0.day <= today }
        let week = HistoryAggregate.valueSummary(days).total
        let todayValue = HistoryAggregate.valueSummary(days.filter { $0.day == today }).total
        let plans = a.planCostMonthly.values.filter { $0 > 0 }
        let planWeek = plans.reduce(0, +) * 7 / 30
        return Figures(today: todayValue, week: week,
                       multiple: planWeek > 0 ? week / planWeek : nil, plans: plans.count)
    }

    /// The analytics day key: a UTC calendar date, "2026-11-03".
    nonisolated static func utcDay(_ d: Date) -> String {
        var cal = Calendar(identifier: .gregorian)
        cal.timeZone = TimeZone(identifier: "UTC")!
        let c = cal.dateComponents([.year, .month, .day], from: d)
        return String(format: "%04d-%02d-%02d", c.year ?? 0, c.month ?? 0, c.day ?? 0)
    }

    /// "$196", "$5,190", "$1.2k" past five figures — whole dollars, because
    /// the figure is an estimate at list prices, not a bill.
    nonisolated static func dollars(_ v: Double) -> String {
        if v >= 100_000 {
            return "$" + String(format: "%.0fk", v / 1000)
        }
        let f = NumberFormatter()
        f.numberStyle = .decimal
        f.maximumFractionDigits = 0
        f.locale = Locale(identifier: "en_US")
        return "$" + (f.string(from: NSNumber(value: v.rounded())) ?? String(Int(v.rounded())))
    }

    /// "110× your plan" / "24× your plans" — none under 1×, where it would
    /// read as a complaint rather than a fact worth a glance.
    nonisolated static func multipleLine(_ f: Figures) -> String? {
        guard let m = f.multiple, m >= 1 else { return nil }
        let n = m >= 10 ? String(format: "%.0f", m) : String(format: "%.1f", m)
        return "\(n)× your plan" + (f.plans > 1 ? "s" : "")
    }
}
