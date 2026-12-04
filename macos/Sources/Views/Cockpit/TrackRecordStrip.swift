import SwiftUI

/// History opens with the track record (design v2): what the autopilot did
/// this week, misses included, and the one figure only llmpilot can give —
/// tokens per 1% of a limit, against your own normal.
struct TrackRecordStrip: View {
    let doc: WeekDoc?
    let cells: [AnalyticsCell]
    var today = Date()

    var body: some View {
        HStack(alignment: .top, spacing: 28) {
            VStack(alignment: .leading, spacing: 4) {
                Text("This week")
                    .font(.system(size: 11, weight: .medium))
                    .foregroundColor(CockpitTheme.sec)
                Text(doc?.record?.line ?? "—")
                    .font(CockpitTheme.numeric(15, weight: .semibold))
                    .accessibilityIdentifier("track-record")
                Text(missLine)
                    .font(.system(size: 11))
                    .foregroundColor(CockpitTheme.sec)
                    .fixedSize(horizontal: false, vertical: true)
            }
            .frame(maxWidth: 420, alignment: .leading)
            let r = LimitDetector.reading(cells: cells, dailyPoints: doc?.dailyPoints ?? [:], today: today)
            VStack(alignment: .leading, spacing: 4) {
                Text("Tokens per 1% of a limit")
                    .font(.system(size: 11, weight: .medium))
                    .foregroundColor(CockpitTheme.sec)
                Text(r.perPercent.map { "≈ \(Self.thousands($0))" } ?? "—")
                    .font(CockpitTheme.numeric(15, weight: .semibold))
                Text(r.verdict)
                    .font(.system(size: 11))
                    .foregroundColor(r.changed ? CockpitTheme.warn : CockpitTheme.sec)
                    .fixedSize(horizontal: false, vertical: true)
            }
            .frame(maxWidth: 300, alignment: .leading)
            .accessibilityElement(children: .combine)
            .help("llmpilot sees both Anthropic's percentages and Claude Code's token logs on this Mac, so it can tell when the same work starts costing more of a limit.")
            Spacer(minLength: 0)
        }
        .padding(16)
    }

    /// "Misses included": the times llmpilot couldn't keep you going.
    private var missLine: String {
        guard let misses = doc?.record?.misses, !misses.isEmpty else {
            return "Misses included — there were none."
        }
        return "Misses included: " + misses.prefix(3).joined(separator: " · ")
    }

    /// "41k", "1.2M".
    static func thousands(_ n: Int) -> String {
        n >= 1_000_000 ? String(format: "%.1fM", Double(n) / 1_000_000) : "\(n / 1000)k"
    }
}
