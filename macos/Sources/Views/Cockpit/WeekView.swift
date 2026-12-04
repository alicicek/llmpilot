import SwiftUI

// Week (design v2): each account's week as daily bars on a 7-day axis, the
// reset, and where 100% lands as a day band — never a fake-precise minute.
// Weekly limits now decide more days than the 5-hour window, and an account
// with no 5-hour limit has nothing else. Every string is the daemon's
// (internal/daemon/week.go, GET /v1/week).

struct WeekDoc: Decodable, Equatable {
    struct Day: Decodable, Equatable {
        var date: String
        var label: String
        var today: Bool?
    }

    struct Row: Decodable, Equatable, Identifiable {
        var accountID: String
        var label: String
        var watched: Bool?
        var limit: GlanceLimit?
        var days: [String: Double]
        var wallBand: String?
        var wallBefore: Bool?
        var caption: String
        var weeklyOnly: Bool?
        var id: String { accountID }

        enum CodingKeys: String, CodingKey {
            case label, watched, limit, days, caption
            case accountID = "account_id"
            case wallBand = "wall_band"
            case wallBefore = "wall_before"
            case weeklyOnly = "weekly_only"
        }
    }

    var range: String
    var days: [Day]
    var rows: [Row]
    var headline: String
    var detail: String
    var useFirst: String?
    var useFirstDetail: String?
    var budget: String?
    var budgetDetail: String?
    var dailyPoints: [String: Double]
    var record: WeekRecord?

    enum CodingKeys: String, CodingKey {
        case range, days, rows, headline, detail, budget, record
        case dailyPoints = "daily_points"
        case useFirst = "use_first"
        case useFirstDetail = "use_first_detail"
        case budgetDetail = "budget_detail"
    }
}

/// History's track record (internal/daemon/record.go).
struct WeekRecord: Decodable, Equatable {
    var switches: Int
    var walls: Int
    var held: Int
    var failed: Int
    var line: String
    var misses: [String]
}

@MainActor
final class WeekModel: ObservableObject {
    @Published private(set) var doc: WeekDoc?
    @Published private(set) var failed = false
    private let api: CockpitDaemonAPI

    init(api: CockpitDaemonAPI) { self.api = api }

    /// Previews and render passes: show a document without a daemon.
    func setForPreview(_ doc: WeekDoc) { self.doc = doc }

    func load() async {
        do {
            doc = try await api.week()
            failed = false
        } catch {
            failed = doc == nil
        }
    }
}

struct WeekView: View {
    @ObservedObject var model: WeekModel
    /// Reloads when the fleet's state moves (a poll, a switch).
    let reloadKey: Date

    static let legend =
        "Bars show each day's share of that account's weekly limit. The band is where 100% lands at this pace."

    var body: some View {
        VStack(alignment: .leading, spacing: 16) {
            if let doc = model.doc {
                header(doc)
                board(doc)
                Text(Self.legend)
                    .font(.system(size: 11))
                    .foregroundColor(CockpitTheme.sec)
            } else if model.failed {
                Text("The week can't load while llmpilot isn't watching.")
                    .font(.system(size: 12))
                    .foregroundColor(CockpitTheme.sec)
            } else {
                ProgressView().controlSize(.small)
            }
        }
        .task(id: reloadKey) { if reloadKey != .distantPast { await model.load() } }
        .accessibilityIdentifier("week-view")
    }

    private func header(_ doc: WeekDoc) -> some View {
        HStack(alignment: .top, spacing: 28) {
            VStack(alignment: .leading, spacing: 4) {
                Text(doc.headline)
                    .font(.system(size: 22, weight: .semibold))
                Text(doc.detail)
                    .font(.system(size: 11.5))
                    .foregroundColor(CockpitTheme.sec)
                    .fixedSize(horizontal: false, vertical: true)
            }
            .frame(maxWidth: 380, alignment: .leading)
            if let first = doc.useFirst {
                card("Use first", first + (doc.useFirstDetail.map { " · " + $0 } ?? ""),
                     "Its weekly quota expires soonest")
            }
            if let budget = doc.budget {
                card("Daily budget", budget, doc.budgetDetail ?? "")
            }
            Spacer(minLength: 0)
        }
        .padding(16)
        .background(CockpitTheme.panel, in: RoundedRectangle(cornerRadius: 10))
        .overlay(RoundedRectangle(cornerRadius: 10).stroke(CockpitTheme.hairSoft))
    }

    private func card(_ title: String, _ value: String, _ caption: String) -> some View {
        VStack(alignment: .leading, spacing: 4) {
            Text(title).font(.system(size: 11, weight: .medium)).foregroundColor(CockpitTheme.sec)
            Text(value).font(CockpitTheme.numeric(13, weight: .semibold))
            Text(caption).font(.system(size: 11)).foregroundColor(CockpitTheme.sec)
                .fixedSize(horizontal: false, vertical: true)
        }
        .frame(maxWidth: 240, alignment: .leading)
    }

    private func board(_ doc: WeekDoc) -> some View {
        VStack(spacing: 0) {
            HStack(spacing: 0) {
                Text(doc.range)
                    .font(.system(size: 11, weight: .medium))
                    .foregroundColor(CockpitTheme.sec)
                    .frame(width: 230, alignment: .leading)
                ForEach(doc.days, id: \.date) { day in
                    Text(day.label)
                        .font(.system(size: 11, weight: day.today == true ? .semibold : .regular))
                        .foregroundColor(day.today == true ? CockpitTheme.text : CockpitTheme.sec)
                        .frame(maxWidth: .infinity)
                }
            }
            .padding(.vertical, 8)
            Divider()
            ForEach(doc.rows) { row in
                rowView(row, days: doc.days)
                if row.id != doc.rows.last?.id { Divider().overlay(CockpitTheme.hairSoft) }
            }
        }
        .padding(.horizontal, 12)
        .background(CockpitTheme.win, in: RoundedRectangle(cornerRadius: 10))
        .overlay(RoundedRectangle(cornerRadius: 10).stroke(CockpitTheme.hairSoft))
    }

    private func rowView(_ row: WeekDoc.Row, days: [WeekDoc.Day]) -> some View {
        // Taller bars read better than true-to-scale slivers: the column is
        // a third of the limit, unless a day used more.
        let scale = max(33, row.days.values.max() ?? 0)
        return HStack(alignment: .center, spacing: 0) {
            HStack(spacing: 8) {
                AvatarInitial(label: row.label, size: 22)
                VStack(alignment: .leading, spacing: 2) {
                    HStack(spacing: 6) {
                        Text(row.label).font(.system(size: 12.5, weight: .semibold))
                        if row.watched == true {
                            Text("Watched").font(.system(size: 11)).foregroundColor(CockpitTheme.sec)
                        }
                    }
                    Text(row.caption)
                        .font(CockpitTheme.numeric(11))
                        .foregroundColor(CockpitTheme.sec)
                        .lineLimit(2)
                }
            }
            .frame(width: 230, alignment: .leading)
            ForEach(days, id: \.date) { day in
                let points = row.days[day.date] ?? 0
                let inBand = row.wallBand.map { WeekLayout.band($0, contains: day.label) } ?? false
                ZStack(alignment: .bottom) {
                    if inBand {
                        // Where 100% lands: amber on an account you can act
                        // on, neutral on a watched one (nothing you do here
                        // changes it).
                        RoundedRectangle(cornerRadius: 4)
                            .fill(row.watched == true || row.wallBefore != true
                                  ? CockpitTheme.rail : CockpitTheme.warnBg)
                    }
                    if day.today == true {
                        RoundedRectangle(cornerRadius: 4).fill(CockpitTheme.wash)
                    }
                    if points > 0 {
                        RoundedRectangle(cornerRadius: 2)
                            .fill(Color(nsColor: .secondaryLabelColor))
                            .frame(width: 14, height: max(2, 44 * CGFloat(min(points, scale) / scale)))
                    }
                }
                .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .bottom)
                .frame(height: 52)
                .padding(.horizontal, 3)
                .accessibilityElement()
                .accessibilityLabel("\(row.label), \(day.label): \(Int(points.rounded())) percent of the weekly limit"
                    + (inBand ? ", around where it reaches 100 percent" : ""))
            }
        }
        .padding(.vertical, 8)
    }
}

enum WeekLayout {
    /// Whether a day band ("Sun" or "Sun–Mon") covers this weekday label.
    static func band(_ band: String, contains day: String) -> Bool {
        band.split(separator: "–").map(String.init).contains(day)
    }
}
