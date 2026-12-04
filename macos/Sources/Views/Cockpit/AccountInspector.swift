import SwiftUI

/// The account inspector (design v2, ⌥⌘I): everything about one account
/// that the lane leaves out — every limit with its reset, its daily times,
/// Keep it rolling, and its actions. The lane shows the limit that binds
/// first; this shows the rest.
struct AccountInspector: View {
    let account: AccountState
    let state: DaemonState
    let active: Bool
    var switching = false
    var onSwitch: () -> Void = {}
    var onSignIn: () -> Void = {}
    var onPlanFromHistory: (() -> Void)?

    private var subhead: String {
        var parts = [account.label]
        if active, let plan = state.glance?.plan, !plan.isEmpty { parts.append(plan) }
        if account.lane?.status == "signed_out" {
            parts.append("signed out")
        } else {
            parts.append(account.pinned ? "watched" : "switchable")
        }
        return parts.joined(separator: " · ")
    }

    private var limits: [Bucket] {
        (account.snapshot?.buckets ?? []).filter { $0.resetsAt.map { $0 > Date() } ?? true }
    }

    private var dailyTimes: [Schedule] {
        state.schedules.filter { $0.accountID == account.id }.sorted { ($0.hour, $0.minute) < ($1.hour, $1.minute) }
    }

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 18) {
                VStack(alignment: .leading, spacing: 3) {
                    Text(account.email.isEmpty ? account.label : account.email)
                        .font(.system(size: 13, weight: .semibold))
                        .textSelection(.enabled)
                    Text(subhead)
                        .font(.system(size: 11.5))
                        .foregroundColor(CockpitTheme.sec)
                }
                if let lane = account.lane, !lane.word.isEmpty {
                    Text(lane.word)
                        .font(.system(size: 17, weight: .semibold).monospacedDigit())
                }

                section("Limits") {
                    if limits.isEmpty {
                        Text("Reading limits…").font(.system(size: 12)).foregroundColor(CockpitTheme.sec)
                    }
                    ForEach(Array(limits.enumerated()), id: \.offset) { _, b in
                        VStack(alignment: .leading, spacing: 4) {
                            HStack {
                                Text(LaneCopy.shortName(kind: b.kind, scope: b.scope))
                                    .font(.system(size: 12, weight: .medium))
                                Spacer()
                                Text("\(b.percentInt)%")
                                    .font(CockpitTheme.numeric(12, weight: .semibold))
                            }
                            BulletMeter(used: b.percent, projected: nil)
                            if let r = b.resetsAt {
                                Text(Format.resets(r))
                                    .font(CockpitTheme.numeric(11))
                                    .foregroundColor(CockpitTheme.sec)
                            }
                        }
                    }
                }

                section("Daily times") {
                    if dailyTimes.isEmpty {
                        Text("No daily times").font(.system(size: 12)).foregroundColor(CockpitTheme.sec)
                    }
                    ForEach(dailyTimes, id: \.id) { s in
                        let fresh = (s.hour * 60 + s.minute + 300) % 1440
                        Text(String(format: "%02d:%02d → fresh at %02d:%02d", s.hour, s.minute, fresh / 60, fresh % 60))
                            .font(CockpitTheme.numeric(12))
                    }
                    if let onPlanFromHistory {
                        Button("Plan from History…", action: onPlanFromHistory)
                            .buttonStyle(.link)
                            .font(.system(size: 12))
                    }
                }

                VStack(alignment: .leading, spacing: 8) {
                    if account.lane?.status == "signed_out" {
                        Button("Sign In Again", action: onSignIn)
                    } else if !active, !account.pinned {
                        Button(switching ? "Switching…" : "Switch to \(account.label)", action: onSwitch)
                            .disabled(switching)
                    }
                    if account.pinned {
                        Text(FleetCopy.watchedLane)
                            .font(.system(size: 11))
                            .foregroundColor(CockpitTheme.sec)
                            .fixedSize(horizontal: false, vertical: true)
                    }
                }
            }
            .padding(16)
            .frame(maxWidth: .infinity, alignment: .leading)
        }
        .accessibilityIdentifier("account-inspector")
    }

    private func section<C: View>(_ title: String, @ViewBuilder _ content: () -> C) -> some View {
        VStack(alignment: .leading, spacing: 8) {
            Text(title)
                .font(.system(size: 11, weight: .semibold))
                .foregroundColor(CockpitTheme.sec)
            content()
        }
    }
}
