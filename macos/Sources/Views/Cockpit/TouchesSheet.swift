import SwiftUI

/// "What llmpilot touches" — trust in one sheet (design v2). Every line is
/// checked against the code it describes: the hosts are the only ones the
/// Go code and Sparkle contact, the Keychain items are the services the
/// code names (switcher.BackupService, setuptoken.Service,
/// pilot.EntitlementKeychainService, TrialMarker.service). Change the code,
/// change this sheet.
enum TouchesCopy {
    struct Item: Identifiable {
        let title: String
        let detail: String
        var id: String { title }
    }

    static let title = "What llmpilot touches"

    static let readsAndWrites: [Item] = [
        Item(title: "~/.llmpilot",
             detail: "Its own settings, your accounts' limits (percentages and reset times only) and the activity log."),
        Item(title: "Claude Code's sign-in in Keychain",
             detail: "Read to see each account's limits, and rewritten when you switch."),
        Item(title: "Keychain: llmpilot-backups",
             detail: "A copy of each account's sign-in, so llmpilot can switch to it."),
        Item(title: "Keychain: llmpilot-setup-tokens, dev.llmpilot.entitlement",
             detail: "Long-lived tokens, only if you save any, and your Pro license."),
        Item(title: "~/.claude.json and your Claude Code config folders",
             detail: "Which account is signed in — rewritten when you switch."),
        Item(title: "Claude Code's settings.json",
             detail: "Only if you install the status line."),
        Item(title: "~/Library/LaunchAgents",
             detail: "Only for daily times, so a fresh window can start while llmpilot isn't open."),
    ]

    static let talksTo: [Item] = [
        Item(title: "api.anthropic.com", detail: "Your limits, read with each account's own sign-in."),
        Item(title: "platform.claude.com", detail: "Refreshing a sign-in when you switch to it."),
        Item(title: "api.llmpilot.dev", detail: "Pro: checkout and license checks. It never sees a Claude sign-in."),
        Item(title: "github.com", detail: "Checking for and downloading updates."),
    ]

    static let never: [String] = [
        "No telemetry and no analytics.",
        "Sign-ins never leave this Mac.",
        "History counts tokens in Claude Code's logs on this Mac. It never shows or sends what you wrote.",
    ]
}

struct TouchesSheet: View {
    var body: some View {
        VStack(alignment: .leading, spacing: 16) {
            Text(TouchesCopy.title)
                .font(.system(size: 17, weight: .semibold))
            section("Reads and writes", TouchesCopy.readsAndWrites)
            section("Talks to", TouchesCopy.talksTo)
            VStack(alignment: .leading, spacing: 6) {
                Text("Never")
                    .font(.system(size: 12, weight: .semibold))
                    .foregroundColor(CockpitTheme.sec)
                ForEach(TouchesCopy.never, id: \.self) { line in
                    Text(line)
                        .font(.system(size: 12))
                        .fixedSize(horizontal: false, vertical: true)
                }
            }
        }
        .frame(maxWidth: 520, alignment: .leading)
        .accessibilityIdentifier("touches-sheet")
    }

    private func section(_ title: String, _ items: [TouchesCopy.Item]) -> some View {
        VStack(alignment: .leading, spacing: 8) {
            Text(title)
                .font(.system(size: 12, weight: .semibold))
                .foregroundColor(CockpitTheme.sec)
            ForEach(items) { item in
                VStack(alignment: .leading, spacing: 1) {
                    Text(item.title)
                        .font(.system(size: 12, weight: .medium, design: item.title.hasPrefix("~") ? .monospaced : .default))
                    Text(item.detail)
                        .font(.system(size: 11.5))
                        .foregroundColor(CockpitTheme.sec)
                        .fixedSize(horizontal: false, vertical: true)
                }
            }
        }
    }
}
