# Changelog

All notable user-facing changes to llmpilot. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/); versions follow
[SemVer](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [1.9.0] - 2026-12-04

One answer on every surface. The menu bar, the cockpit and the status
line now say the same thing about when Claude will stop and what happens
next, and the menu bar lists every limit on every account. **Offer
change:** the lower "last offer" price (£5.99 / $7.99) is retired; the
price is £9.99 / $12.99 for everyone, including installs that were shown
the lower one. The trial is still 4 days and nothing about your accounts'
data changes. **Needs macOS 14** (was 13): a Mac on macOS 13 stays on
1.7.1. There is no 1.8.

### Added

- **One answer everywhere.** llmpilot works out one of five states
  (you'll last, a switch is coming, it needs you, you're stopped, it
  isn't watching) and words it once. The menu bar icon, its window, the
  cockpit's Today view and the status line all show that same line:
  "Lasts until it resets", "Runs out tonight ≈ 21:00", "Switching to
  theo in ≈ 25 min".
- **Every limit, on every account.** The menu bar lists each limit the
  account you're on has (5-hour when the account has one, Weekly, and
  each model's, such as Fable) with how much is used and when it resets.
  Your other accounts show their limits too, with the email under the
  name, so two accounts with the same name are easy to tell apart.
- **Rename an account.** Point at an account in the menu bar and click
  the pencil, or right-click and choose Rename. The email stays under
  the new name. Clear the name to get the default back.
- **Switches you can see coming, hold, and undo.** A planned switch is
  announced up to 30 minutes ahead. Hold skips it; Switch Back undoes a
  switch for 10 minutes after (also `llmpilot switch back`). A pause
  always has an end.
- **What your use is worth.** The menu bar shows what your Claude Code
  use on this Mac would cost at API list prices, today and over the last
  7 days, and that week against what your plans cost. With usage credits
  on, it also shows what Claude has charged past the plan this month.
- **Week view.** Each account's week as daily bars of its weekly limit,
  where 100% lands at this pace, which account's quota expires soonest,
  and a daily budget.
- **Track record.** History opens with what the autopilot did this week,
  misses included, and "tokens per 1% of a limit" against your own
  normal, so a quiet change to Anthropic's limits shows up.
- **Account inspector.** Click an account in the cockpit (or ⌥⌘I) for
  every limit and every action in one place.
- **A real Settings window.** ⌘, from anywhere, with General, Autopilot,
  Status Line and Pro panes, including how early the autopilot switches.
- **When the menu bar icon is hidden, the cockpit says so** and opens
  macOS's Menu Bar settings in one click.

### Changed

- **Four kinds of notification, and nothing else.** A heads-up when a
  limit is coming and nothing will move you; a note when you're at a
  limit; a quiet receipt when the autopilot switches you; and one notice
  a day for a problem only you can fix. Each has one button that fixes
  it. Percentage alerts (75%, 90%) are gone, and there is no banner
  while llmpilot is in front.
- **The status line is the same answer, in at most 40 columns:**
  "rin → theo ≈ 15:32", "rin · wall ≈ 15:40 · theo ready". It no longer
  shows an email. The old line stays as a preset if you chose it.
- **The menu bar icon is one ring that macOS tints itself.** Its shape
  changes with the state, so it reads without colour, and VoiceOver
  reads the answer aloud. The four-way icon picker is gone.
- **The cockpit opens on Today**, with the same headline as the menu
  bar, then one line and one meter per account. Health shows nothing
  when all is well.
- **The autopilot uses quota that expires soonest first.** Among
  accounts with room it picks the one whose weekly limit resets first.
  "Keep it rolling" keeps to working hours (09:00–20:00) unless an
  account is set to run through the night.
- **Weekly forecasts follow the hours you work.** They spread the week's
  pace over your usual hours, from four weeks of local Claude Code logs
  (token counts per hour only), instead of assuming even use around the
  clock.
- **A limit that has reset says so.** For an account llmpilot hasn't
  been able to read for a while, a limit whose reset time has passed
  reads "reset" instead of the last percentage it saw, days old.
- **History opens at once.** The charts you saw last stay on screen when
  you close and reopen the window, or relaunch the app, and refresh
  quietly behind; each range you've opened (Today, 7d, 30d, 1y) is kept.
  The very first load shows the cards' outline instead of "Loading
  history…". History is always shown now, not folded away.
- **Plain words.** The app says "not watching" and offers Start Watching
  instead of naming a "daemon" or sending you to Terminal. Buttons use
  Title Case like the rest of the Mac.
- **The README and FAQ quote Anthropic's current terms** (as of
  2 November 2026) and say what llmpilot stores.

### Removed

- **The lower "last offer" price.** Closing the price screen used to
  show £5.99 / $7.99 as a last offer. The close button now just closes.

### Fixed

- **Turning the autopilot off in Settings works at once.** It used to do
  nothing until the background helper restarted.
- **Notifications you denied stay denied.** llmpilot used to fall back
  to a banner that appeared to come from Script Editor.
- **The price screen no longer says a renewal is cancelled** for a
  one-time charge that never renews, or that cancelling "takes one
  click". It says nothing renews and where to cancel.
- **The trial-ended screen counts the autopilot's switches.** It always
  read zero.
- **Changing a setting no longer cancels a pause.**
- **Nothing llmpilot's background helper answers is kept in an HTTP
  cache on disk** any more.
- **History no longer re-reads long sessions from the start.** A live
  Claude Code session's log only grows, but every History load read all
  of it again — about 50 seconds with a few big sessions running. Big
  logs are now read on from where the last read stopped.

## [1.7.1] - 2026-11-01

A tidier status line install. No price, trial length, offer, or
account-data changes.

### Fixed

- **The status line's keep-or-replace question fits.** When Claude Code
  already shows another status line, Settings now asks under the row at
  full width in two short lines, instead of six cramped lines with
  buttons cut to "Keep b…" and "Repla…".

## [1.7.0] - 2026-11-01

Simpler Settings: plan cost is read from each sign-in, and the status line
is one row. No price, trial length, offer, or account-data changes.

### Changed

- **Plan cost is read, not typed.** History's value readout now knows what
  each account's plan costs from its own sign-in (Pro $20, Max $100, Ultra
  $200 a month, list prices), so Settings no longer asks for it. The old
  field only showed a grey "200" that was never saved.
- **One status line row.** Settings had "Statusline" and "Terminal
  statusline" side by side. There is now one "Status line" row: Install
  when it isn't in Claude Code yet, Customize once it is.
- **A shorter Pro section.** With Pro on, the restore-by-email and
  recovery-code fields are gone from this Mac's Settings; one line says
  how to turn Pro on on another Mac.
- Usage notifications now read "Notifies when a limit passes 75% and 90%."

## [1.6.3] - 2026-11-01

A quieter board. No price, trial length, offer, or account-data changes.

### Changed

- **No banner when you click a lane that can't book.** Clicking the track
  of an account with no 5-hour limit, or one that keeps its windows
  rolling, now does nothing — the lane's own note already says why.

## [1.6.2] - 2026-11-01

History's cards line up. No price, trial length, offer, or account-data
changes.

### Fixed

- **History cards line up.** Two cards side by side now end level, instead
  of the shorter one floating in the middle of the row with uneven gaps.

## [1.6.1] - 2026-11-01

A quieter activity list, and a fix for clicks on an account with no
5-hour limit. No price, trial length, offer, or account-data changes.

### Changed

- **Activity is folded away.** The list of what llmpilot did now sits
  under one "Activity" row at the foot of the cockpit, closed until you
  open it, and says how many starts failed today when any did. Each line
  is a time and a plain sentence: no event labels, a mark only on
  failures, repeats folded into one line, and the Mac's wake bookkeeping
  left out.
- **Plainer wording for daily times.** A daily time is named by its time
  ("01:15 nudge opened a fresh window on work · resets 06:15") instead of
  its internal ID, and a failure says what went wrong in words.

### Fixed

- **Clicking the track of an account with no 5-hour limit no longer books
  hidden daily times.** Each click used to save a daily time the track
  then kept out of sight, so nothing seemed to happen. A click now says
  why there is no window to start (the same for an account that keeps
  its windows rolling), and the track counts any daily times it hides
  beside a button that removes them.
- **Accounts with no 5-hour limit stay quiet.** Their daily times no
  longer add a "skipped" line to the activity list three times a day, and
  no longer wake the Mac — there is no window for them to start.

## [1.6.0] - 2026-11-01

Windows that start themselves, a forecast of when you'll hit your limit,
and plans from your own history — and accounts that no longer have a
5-hour limit are handled as such. No price, trial length, offer, or
account-data changes.

### Added

- **Keep it rolling.** A switch on each account starts a new 5-hour window
  the moment the current one resets, day and night, with no times to pick.
  While it is on, the account's fixed daily times pause (they come back
  when you switch it off), and the board shows the next windows as dashed
  blocks.
- **Start the next window at the reset.** One tap under an account's
  limits starts the next window the moment the current one resets, once.
- **When you'll hit the limit.** The board and the menu bar show, from
  your live pace, when the 5-hour window reaches 100% and whether that is
  before it resets. One notification per window when you are on pace to
  hit it within the hour.
- **Plan your day from your history.** Fresh window → Plan from my history
  reads three weeks of your Claude Code use and sets daily times so your
  limit resets while you work.
- **Accounts with no 5-hour limit.** Anthropic has removed the 5-hour limit
  from verified Ultra accounts (formerly Max 20x), account by account.
  llmpilot reads each account's own usage: one with no 5-hour limit says
  so, shows its weekly pace instead (and notifies a day ahead when you are
  on pace to hit the weekly limit before it resets), and never starts,
  schedules, or rolls a 5-hour window on it. Its daily times are skipped.
  Accounts that still have a 5-hour limit — Pro, Max, and Ultra accounts
  not yet verified — keep everything.

### Fixed

- **Daily times start their window again when Claude Code lives in your
  home folder** (`~/.local/bin`, where its own installer puts it). A
  scheduled start runs in the background, without your shell's PATH, and
  failed there with "claude: executable file not found"; it now finds
  Claude Code the way sign-in does.
- A time near midnight is no longer cut off at the board's right edge.
- History no longer lists a "mac will wake" line for every change you make
  to a schedule.
- macOS names llmpilot's schedule jobs "llmpilot" in its background-activity
  notice instead of "caffeinate". Existing jobs are rewritten once after the
  update, so macOS may show that notice once more, now naming llmpilot.

## [1.5.2] - 2026-10-31

Someone who paid for Pro is never offered the trial or a discount, and Pro
comes back by itself after a reinstall. No price, trial length, offer, or
account-data changes.

### Fixed

- **Pro comes back by itself after a reinstall.** Reinstalling llmpilot on
  the Mac you bought Pro on no longer locks the autopilot until an email
  restore: the app picks up the purchase already stored on this Mac and
  confirms it with the license server as soon as it starts.
- **Pro shows as on right after an update or a restart.** The menu bar and
  the board no longer treat a paid license as missing until the weekly
  online check runs.
- **Someone who paid is never offered a trial or a discount.** If a
  purchase is stored but off on this Mac, every "Turn on the autopilot"
  button opens Settings, which says why: "Pro — checking your license"
  while it waits for the license server, or "Pro — not on this Mac yet"
  with the email box, for a purchase that belongs to another Mac.

### Removed

- **The "also signed in outside the fleet" warning.** Signing in to the
  same Claude account in another Claude Code folder is fine: each sign-in
  is its own, so llmpilot keeps refreshing the account instead of pausing
  it and letting its numbers go stale.

## [1.5.1] - 2026-10-31

Add account is now just the sign-in, and the health panel moves a sign-in
into the fleet itself. No price, trial length, offer, or account-data
changes.

### Changed

- **Move into the fleet runs from the health panel.** When the health
  check offers to move a sign-in into the fleet, the button now moves it
  right there, with the same two-click confirm, instead of opening Add
  account.

### Removed

- **The list of Claude folders found on this Mac.** Add account no longer
  lists other Claude Code sign-ins it finds, and the menu bar and the Add
  account button no longer count them. You know which account you want to
  add: Add account is now just Sign in with Claude. The menu bar's empty
  state still offers to add the account already signed in on this Mac.

## [1.5.0] - 2026-10-30

Adding an account now signs in through Claude Code itself, so it works the
same way Claude Code's own sign-in does. No price, trial length, offer, or
account-data changes.

### Changed

- **Add account signs in through Claude Code.** Sign in with Claude starts
  Claude Code's own sign-in: your browser opens on Claude's page, and the
  account joins the fleet when you approve. llmpilot no longer runs a
  sign-in of its own, so the "rate-limited" and "unknown, expired, or
  already used" errors are gone. If the browser doesn't open, **Browser
  didn't open?** gives you the sign-in link and a box for the code the page
  shows. This needs Claude Code installed; if it isn't, the sheet says so
  and links to the install guide.
- **Adding an account never switches Claude Code.** A new account is stored
  ready to switch to, and the account Claude Code is using stays put.
  Signing in to the account Claude Code already uses, or when Claude Code
  has no sign-in at all, makes that account the active one.
- **Sign in again starts straight away with the account filled in**, from
  the doctor, the menu bar, onboarding, and the Add account sheet. A fresh
  sign-in also clears an account's "sign in again" warning without having
  to switch to it.

### Removed

- **Sign in in this window.** Signing in always happens in your browser,
  where your password manager works.

### Fixed

- **Signing in again to a watched account keeps it watched.** The fresh
  sign-in goes into the account's own folder, so the terminal that uses that
  folder works again, instead of the account turning switchable.
- Signing in again to an account keeps the MCP server sign-ins Claude Code
  stores alongside it, instead of signing you out of those servers.
- If the browser approves a different account than the one you asked to sign
  in again, or an account you already added, the sheet says so instead of
  reporting success.
- Signing in to an account whose email differs only in letter case from one
  already in the fleet no longer adds it a second time.
- Example accounts in onboarding and screenshots use reserved example
  addresses that can't reach a real person.

## [1.4.1] - 2026-10-08

A security fix: other user accounts on the same Mac can no longer read
your llmpilot data from the daemon. No price, trial length, offer, or
account-data changes.

### Fixed

- **Other user accounts on the same Mac can no longer read your llmpilot
  data.** Account emails, usage, schedules, settings, detected Claude
  folders, project activity, and the statusline's line — including any
  commands it runs — now need the same session token in `~/.llmpilot` that
  every change already needed. The app, the CLI, the statusline, and
  `llmpilot open` send it for you. If you installed the CLI with Homebrew,
  run `brew update && brew upgrade --formula alicicek/tap/llmpilot`: an
  older CLI cannot read from an updated daemon. Then, whether or not you
  also use the app, restart the daemon with
  `launchctl kickstart -k gui/$(id -u)/dev.llmpilot.daemon` — the app may
  not restart a daemon that Homebrew started, and a running one serves the
  old way until it restarts. A cockpit browser tab opened without its
  session token, for example by pasting its address into a new tab, now
  says the token is missing instead of showing your data: run
  `llmpilot open` to reopen it.

## [1.4.0] - 2026-10-06

The statusline can print two rows, its chips move with your pointer, and
the editor previews the line at your terminal's real width. No price, trial
length, offer, or account-data changes.

### Added

- **Split the statusline into two rows.** A New line segment ends the first
  row and starts a second — one per line. Claude Code never wraps a
  statusline: a row wider than the terminal is cut with "…". With New line,
  a long line moves its tail below instead of losing it, and each row fits
  the terminal on its own, so a crowded second row never costs the first
  one anything. Drag New line from the editor's tray like any other
  segment, or add `{"id": "newline"}` to `~/.llmpilot/statusline.json`.

### Changed

- **Chips move with your pointer.** In Settings → Statusline → Customize
  statusline, a chip you press lifts and follows the pointer while the other
  chips slide aside to open the gap where it will land. Drop it in the tray
  to take it off the line; press Escape or drop it anywhere else and it goes
  back. A click still opens its options, keyboard and VoiceOver actions are
  unchanged, and with Reduce Motion on the chips move without sliding or
  scaling.
- **The preview shows your line at your terminal's width.** Each time
  Claude Code runs the statusline, llmpilot notes the width it reports (a
  single number, kept in `~/.llmpilot/statusline-width.json`). The editor
  previews at that width — each row in a box as wide as your terminal, cut
  with "…" exactly where Claude Code cuts it — and a caption names the
  width. Until Claude Code has run the line once, the preview uses 120
  columns and says so. The preview no longer scrolls sideways.

### Fixed

- **A line break in a folder or branch name stays off your statusline.**
  Control characters in segment text are dropped before printing, so they
  can no longer push part of the line onto an extra row.

## [1.3.6] - 2026-10-03

The statusline becomes something you install and arrange from the app, and
the board, History, the doctor card, setup, and Settings get fixes. No price,
trial length, offer, or account-data changes.

### Added

- **Install the statusline from the app.** Settings has a new Terminal
  statusline row with an Install statusline button, and the doctor's
  "Claude Code is not showing your runway" note carries the same button — no
  terminal needed. It changes only the `statusLine` value in Claude Code's
  `~/.claude/settings.json` (the file is rewritten, so key order and
  indentation are normalized; before llmpilot first adds its line, the
  original is saved as `settings.json.orig`). If Claude Code already runs another tool's
  statusline, the first press writes nothing to settings.json and asks you
  to choose: Keep both (yours renders above the llmpilot line) or Replace it
  (the old line is saved to `~/.llmpilot/statusline-replaced.json`). Claude
  Code shows the line on its next prompt in terminals that use `~/.claude`.
  There is no in-app uninstall yet — the app's own binary does it:
  `CLAUDE_CONFIG_DIR= /Applications/llmpilot.app/Contents/Resources/llmpilot statusline uninstall`
  (the empty `CLAUDE_CONFIG_DIR=` keeps it on `~/.claude`, where the button
  wrote).

### Changed

- **The statusline editor is rebuilt around chips you drag.** Settings →
  Statusline → Customize statusline shows your line as chips, each showing
  its own real output, above a dashed tray of the segments not in your line.
  Drag a chip between the two, or along the line to reorder it. Click a chip,
  or press Space on it, for its options, including Move left and Move right;
  VoiceOver can add, remove, and move chips too. Picking a preset fills the
  line; editing the line switches the picker to Custom. The full preview
  underneath is still the exact line llmpilot will print.
- **A clean doctor report takes one line.** When nothing is wrong and only
  notes remain, the doctor card folds to "No problems found — all 14 checks
  ran." with the notes one click away, so the board starts near the top of
  the window.
- **Auto-switch never shows on while nothing would switch.** The Settings
  toggle appears only while the autopilot is active. Otherwise the row says
  "Needs the autopilot — nothing switches until it is on." with a button to
  turn it on, or that it is not included, on a build compiled from source.
- **Adding accounts during setup shows one state per account.** Each row
  says for itself whether that account was added; a failed one reads "Could
  not add" with Sign in again on the same row. The separate count banner is
  gone.
- **The menu bar's empty state points at Add account.** With no accounts,
  the popover now names the Add account button instead of sending you to a
  terminal, and the popover and the cockpit describe a watched account in
  the same words.

### Fixed

- **Other user accounts on the same Mac can no longer change your llmpilot
  setup.** Switching accounts, adding one, editing schedules, changing
  settings, and saving the statusline now need the session token in
  `~/.llmpilot` that only your user can read, as signing in and Pro actions
  already did. The app and `llmpilot open` send it for you; nothing to do.
- **A `~/.claude/settings.json` that links to another file stays a link.**
  Installing or removing the statusline now writes into the file the link
  points to instead of replacing the link with a plain file.
- **The board keeps its full 24-hour axis with the Inspector open.** The
  timeline leaves room for the Inspector before laying out its hours, and
  drops an hour label that would run into the "24h · local" caption instead
  of overlapping it.
- **History's Rhythm heatmap is empty when there is no usage.** An hour with
  no usage draws an empty cell instead of a shaded one, and the hour and day
  labels line up with the cells — day labels no longer cut off to "…".

## [1.3.5] - 2026-08-29

One-click restore from the recovery email, on the Mac app only. No price,
trial length, offer, or account-data changes.

### Added

- **The recovery email restores Pro in one click.** The page the email
  links to now has an "Open llmpilot" button: on the Mac you're restoring,
  it hands the one-time code to the app so you don't retype it. The app
  asks you to confirm ("Restore Pro on this Mac?") before it turns Pro on —
  so a link you didn't request changes nothing if you decline. The typed
  code still works exactly as before, and remains the way to restore from
  a phone or a Mac that doesn't have llmpilot yet.

### Fixed

- **Restoring right after installing waits for the app to be ready.**
  Opening the link on a fresh Mac launches llmpilot; the restore now waits
  for it to finish starting instead of failing, and says what to do if
  something is off.

## [1.3.4] - 2026-08-28

Checkout moves to your browser. No price, trial length, or offer changes:
£9.99 / $12.99 after the 4-day free trial, and the one lower offer at
£5.99 / $7.99, are exactly what 1.3.1 through 1.3.3 sold. Nothing about
accounts, schedules, or settings data changes.

### Changed

- **The trial button opens checkout in your browser.** Pressing it now
  opens the payment page in your default browser instead of a window
  inside the app — which means Apple Pay (Safari), Google Pay (Chrome),
  your browser's saved cards, and one-click checkout appear where your
  browser supports them. The in-app window remains only as a fallback for
  the rare case the browser cannot be opened. The ✕ on the price screen
  is dimmed from the press until the browser has the page; once it does,
  the ✕ closes the screen and the purchase carries on in the browser.
- **Backing out is understood immediately.** Leaving the checkout page via
  its back arrow tells the app right away: the page you left can no
  longer charge you, and the price screen offers its one lower price
  within seconds instead of after a timeout. Closing the tab without
  backing out is answered more slowly (about ten minutes), and a payment
  made later in a still-open tab is always honored — the app keeps
  checking for it for as long as the page stays payable, so a late
  payment turns Pro on rather than disappearing.
- **One payable checkout at a time.** Starting a new checkout closes any
  earlier still-open payment page for this Mac, and a Mac whose license
  is already active is never sold a second one.

### Fixed

- **The sign-in retry says what it does.** When the sign-in server is
  rate-limited, the message now says that trying again starts a fresh
  sign-in and that the interrupted attempt's code is used and will not
  work again — instead of implying the same sign-in resumes.
- **The checkout web pages read like answers.** The page after paying
  confirms and points back to the app; the page after backing out says
  plainly that nothing was charged.

## [1.3.3] - 2026-08-19

Two fixes to the Pro price screen's lower offer, on the Mac app only. No
price, trial length, or offer changes: £9.99 / $12.99 after the 4-day
free trial, and the one lower offer at £5.99 / $7.99, are exactly what
1.3.1 and 1.3.2 sold. Nothing about accounts, schedules, or settings data
changes.

### Fixed

- **The lower offer is decided for the checkout you actually closed.**
  Backing out of a checkout without paying arms the price screen's one
  lower offer — on the screen itself if it is still open, otherwise the
  next time it opens. That decision is reached about ten seconds after
  the payment window closes, and until now it did not know which window
  it was about: back out, press the trial button again inside those
  seconds, and the lower offer armed behind the new full-price checkout —
  the screen re-drew at £5.99 with £9.99 struck through while the open
  window still charged £9.99. Every checkout press and payment window on
  the install is now a numbered event, and a closed window's verdict
  counts only while that window is still the newest; a newer press
  anywhere voids it. What you pay was always, and remains, what the
  payment window says — a closed window's verdict can no longer paint a
  stale price behind a newer one.
- **The ✕ waits for the checkout.** Pressing the trial button takes a
  moment — the app asks the payment server for a checkout — and in that
  moment the price screen's ✕ still worked: it armed the lower offer and
  re-drew the screen at £5.99, and then the full-price payment window the
  button was opening landed on top of it. The ✕ is now dimmed and does
  nothing from the press until that payment window has closed; the
  window's own Cancel is the way out. And for the ten seconds after it
  closes, while the app is still finding out whether you paid, the ✕
  closes the screen and leaves the lower offer to that answer — it is
  no longer decided ahead of it.

## [1.3.2] - 2026-08-19

A fresh-install audit of 1.3.1 found eight defects across first run, the
Pro screens, and Settings. All of them are fixed here, along with what
fixing them turned up, and the first-run window was reshaped to fit its
content. Nothing about accounts, schedules, or settings data changes.

### Changed

- **The first-run window fits its content.** The tour and price screens
  floated a narrow column in an 860×560 canvas — the progress dots sat
  against the window edges while the content sat far inside them. The
  window is now 616×540 and the dots, headline, card, and footer share
  one centred 560pt column, so the margins are equal on both sides and
  the top, like a mobile onboarding card.
- **The schedule demo's hour axis is decided by geometry.** Labels sit
  every two hours, and one that would collide with the "now" pill or the
  corner caption drops out instead of overprinting it — at this window
  width the axis reads 00 02 04 06 08 · 10:20 · 14 16 18.
- **The switch demo says how long the rested account rests.** Its
  caption names the wait beside the reset clock (e.g. "Resets at 17:19 ·
  ~3h") instead of leaving the subtraction to you.
- **Settings' license actions are real buttons.** Turn on the autopilot,
  Restore by email, and Restore with code were bare grey text beside real
  buttons in the same sheet; they are now plain macOS buttons, and the
  two Restore buttons stay dimmed until their field has something in it.

### Fixed

- **The window's minimum size is enforced.** A real edge drag could take
  the cockpit down to under a quarter of its 1000×700 minimum, clipping
  every panel mid-word. It now stops at the floor, and a new end-to-end
  gate drags the window edge with real mouse events to prove it.
- **The reopened Pro screen is opaque.** Opening Pro again from the board
  drew the Free/Pro comparison over a translucent backdrop with the
  cockpit reading through it.
- **Two rows, one address — both name their folder.** When the same email
  is signed in from one folder and signed out in another, first run's
  account inventory showed both rows with no folder on either, and the
  screen read as contradicting itself.
- **The schedule demo's status swaps cleanly.** "Booked — opens 07:00"
  and "In use — resets 12:00" were crossfaded on top of each other for a
  beat at each change; the swap is now instant.
- **The progress dots count the screens you actually walk.** The strip
  no longer counts a screen that only a buyer ever sees, so it stops
  promising a step the flow cannot give you; the confirmation screen
  keeps its layout instead of jumping when the strip goes.
- **The trial's article can no longer go wrong.** The trial length comes
  from the payment server while the words around it hardcoded "a" —
  right for the 4-day trial on sale, wrong for any length that takes
  "an". The article now follows the number's sound. The lower offer's
  line also gained its full stop: "Same trial, lower price."
- **The payment server's fallback trial is the trial on sale.** If the
  configured trial length ever went missing, the server fell back to 8
  days — quoting it in the paywall's consent copy, sending it to Stripe
  as the charge date, and, at that length, switching off the emails that
  warn people before they are charged. The fallback is now 4, pinned
  equal to the deployed value by a test, and the release script refuses
  to ship while the live server disagrees with the tree.

## [1.3.1] - 2026-08-17

The build the launch posts point at: a fresh-user walk of 1.3.0 on a
reset Mac (real download, real Gatekeeper) found one dead end and a dozen
first-ten-minutes defects. All of them are fixed here; nothing about
accounts, schedules, or settings changes.

### Added

- **The price screen makes one lower offer before it closes.** Press ✕ and
  the first time it re-draws with the lower price instead of closing —
  £5.99 / $7.99, the same free trial, quoted live from the payment server,
  the previous price struck through, no deadline attached. Press ✕ again
  and it closes. Backing out of checkout without paying arms the same
  single offer for the next time the screen opens. It happens once per
  install, and buying at any price — or restoring a purchase — ends it
  permanently.

### Fixed

- **The cockpit no longer goes click-dead after the first board tap.** On
  macOS 26.5 the first tick sound of a session could throw inside the
  click that played it, after which every button in the window ignored
  the mouse while hover, menus and the window frame still worked — it read
  as frozen and a relaunch did not clear it. The sound engine is now built
  before it starts and never runs inside a click; a new end-to-end gate
  posts real mouse clicks (not accessibility presses) to prove the window
  stays alive.
- **A rate-limited sign-in reads as one.** A first sign-in that met a 429
  used to pause every account's token refresh for 24 hours and the doctor
  called it "a token refresh". A sign-in 429 now pauses refreshes for one
  hour, the doctor says a sign-in was rate-limited and that signing in
  still works, and the browser tab says "you can close this tab" once
  instead of "try again" twice.
- **No "unregistered" nudge on first launch.** The daemon posted an event
  and a notification naming the very account first run was about to add.
  The nudge now waits until a fleet exists — it is for a new sign-in
  appearing later.
- **The cockpit comes to the front when it should.** Opening the sign-in
  window from the menu bar and closing it could leave the cockpit opening
  behind the previous app with that app's menu bar.
- **First run's account inventory shows what you own.** Each detected
  account now carries the same live lane the menu bar shows (5-hour,
  weekly, and per-model bars with percent and reset time), a folder whose
  sign-in is gone is listed as signed out with a Sign in again button
  instead of vanishing, Add account is a real button, and the copy agrees
  in number with the count.
- **The switch demo tells its whole story.** The first account's percent
  is visible as it climbs and reads 97 at the switch; the second account
  starts moving after the handoff so you can see work continue. Demo
  identities read as real addresses.
- **The price screen breathes.** More room in the price card, and its
  footer holds Restore a purchase only — the reminder day is chosen on its
  own screen.
- **The board fits the window — any window.** The 24-hour axis derives
  from the live width instead of a fixed 1400pt row inside a hidden
  scroller (the day used to clip at about 18:00 at the size the window
  opens with), and the lane column shows Fable, not F, with the full reset
  time.
- **A calmer cockpit header.** The permanently green Daemon active pill is
  gone (the slot shows only Connecting or Not running), the ? and settings
  controls sit left of Add account and Fresh window, and the guided tour
  has three steps. The first-run window is fixed at its designed size; the
  cockpit stays resizable.
- **A rate-limited sign-in offers an explicit retry.** The sheet says to
  wait a minute and its primary action reads Try again.

## [1.3.0] - 2026-08-14

### Added

- **The autopilot now rides each account to its own edge.** Instead of
  switching at a fixed 90%, it watches how fast each account is actually
  burning and switches when the wall is about 8 minutes away — up to 97%
  on a Max 20× plan when the pace says that's safe, and earlier when a
  hot session genuinely needs it. With no burn data yet (right after a
  restart, or an account that just went quiet) it falls back to the old
  90% rule rather than guess. Setting `threshold_percent` in config.json
  still pins the old fixed behaviour exactly.
- **Watch-only accounts tell you when they could help.** If the autopilot
  wants to switch and the only headroom left sits on an account you added
  as watch-only, you get one notification naming it — moving it into the
  fleet stays a two-click choice that is always yours.
- **Account rows show the plan.** Detected sign-ins carry their
  subscription tier (Pro, Max 5×, Max 20×) in the first-run inventory.
- **Turning Pro on lists your watch-only accounts** with a Make
  switchable button right on the confirmation screen, so paying never
  leaves the autopilot with nothing it is allowed to switch to.

### Changed

- **The cockpit is fully native now.** The window looks the same but is
  built from real macOS controls instead of an embedded web page — faster
  to open, resizable, and readable with VoiceOver. Real macOS notification
  banners replace the old script-based ones, and a guided tour introduces
  the board the first time you open it. Nothing about your accounts,
  schedules, or settings changes or needs migrating.
- The browser cockpit (`llmpilot open`) is still there for a CLI-only
  install with no app.
- **First run answers the questions it used to skip.** The add-account
  screen explains what pressing the button does, shows an example of an
  added account, and states where your sign-in lives: in your Mac's
  Keychain, only ever seen by Anthropic, with no telemetry. The switch
  demo now climbs to 97% and switches one tick under the wall — the same
  behaviour the autopilot ships with.
- Every cockpit sheet uses one even margin all the way around, with the
  close button where macOS dialogs put it.

### Fixed

- **Only usable sign-ins are listed and added on first run.** A folder
  whose sign-in has lapsed is no longer counted, listed, or auto-added
  into a failure it cannot survive; it gets a sign-in-again button
  instead, and an add that fails says so on the screen that promised it.
- The multi-account inventory screen now actually appears for fresh
  multi-account Macs instead of being skipped by a race with detection.
- The scheduler's axis no longer overlaps its own caption, and the demo
  screens disclose their example numbers everywhere real accounts appear.

## [1.2.7] - 2026-08-06

### Changed

- **First run explains the problem before it asks you for anything.** It opens
  on the moment you already know — a session limit filling up and stopping you
  mid-thought — then shows the accounts already signed in on this Mac and the
  headroom you could not see, and only then asks to add them. The autopilot
  switching and the scheduled window each get a screen of their own, shown on
  your own accounts once they are added.
- **The price comes last, on the screen that takes the payment.** Everything
  you are agreeing to — the trial length, the exact amount, the date you are
  charged, the day we email you, and how it appears on your statement — now
  sits together on the one screen with the payment button, instead of being
  split across two.
- **You choose when to be reminded before you see a price.** The reminder
  screen states no amount; it names the day your free days end and asks which
  day the email should land. Your choice carries through to the payment
  screen, and it stays changeable from there.
- **A short comparison of free and Pro** appears before the ask, with the free
  column showing what it honestly is: watching every limit, switching by hand,
  the statusline and analytics all stay free.

### Fixed

- **Add account no longer tells you to sign in to an account you are already
  using.** A second folder holding an account llmpilot already watches is now
  named as exactly that — one account means one limit, so the extra folder
  adds no headroom — instead of reading as a signed-out account needing a
  fresh login.
- **The paused screen can be closed.** When a trial had ended, that screen
  offered no way out except reloading the window.

## [1.2.6] - 2026-08-04

### Added

- **First run now walks you through it, one screen at a time.** Your accounts,
  then the autopilot shown switching away from a wall before you hit it, then
  the offer, then when you want to be reminded, then what is on. The switch
  demonstration runs on your own accounts once there are two of them, and says
  so plainly when it is running on a sample instead.
- **A short guide points at your own cockpit.** It spotlights your live usage,
  the control that moves you to an account with room, booking a window ahead
  of time, and where llmpilot keeps running once the window is closed. It
  appears once and stays available from the toolbar afterwards.

### Changed

- **Accounts are grouped by who they are, not by folder.** Two folders holding
  the same account collapse into a single row that says so — watching both
  adds no headroom, because they share one limit. A genuinely separate account
  is named as what it is: the one the autopilot switches to.
- **Switching to another account is a control on that account's own row**,
  beside its name, rather than a small link below its usage bars.
- **llmpilot starts with your Mac by default.** The daemon always did; the menu
  bar icon did not, so after a restart it was simply gone. The switch stays in
  the gear menu, and first run now says where the icon lives and that a menu
  bar manager such as Ice or Bartender can hide it.

### Fixed

- **Folders whose sign-in is gone are no longer offered as accounts.** A Claude
  folder remembers which account it belonged to even after the sign-in itself
  is gone, so llmpilot listed it as available and then refused to add it. It
  now tells you the folder is signed out and what to do about it.
- **You can paste into the in-app sign-in window.** The code field could not
  take ⌘V — which was the one thing that window was for. Pasting also works
  with Caps Lock on, and in the cockpit and checkout windows.
- **Booking a fresh window without the autopilot answers with the offer, not
  an error.** It used to fail with the daemon's own internal wording and point
  at recovering a licence you never had. Lanes also stop inviting a click they
  cannot honour.
- **The marker at the end of a usage bar only appears where it means
  something.** On a fresh or idle account it sat alone with nothing to
  reference; it now shows from the warning threshold up, where a rounded fill
  end starts passing for a full bar.

## [1.2.5] - 2026-08-03

### Changed

- **The ask is one clear offer: try free for 4 days, then £9.99 once, yours
  for life.** The trial is the purchase — card up front, a single charge at
  trial end, renewal cancelled automatically. The old full-price-first
  ladder (discount step, no-card step, "keep using the free tools" link) is
  gone; closing the paywall instead surfaces the standing lower price once,
  struck honestly against the regular one.
- **You pick when the trial reminder email lands.** Two days or one day
  before the charge, chosen beside a timeline of the real dates — and the
  choice drives the actual email, not just the copy on screen.
- **Trial-reminder and license-recovery emails now arrive reliably.** They
  are delivered through a dedicated provider with per-message delivery
  logs; previously a recovery email could fail without leaving a trace.

### Fixed

- **A nearly-full usage bar no longer reads as completely full.** Every
  usage track now ends in a visible tick, and the menu bar's account rows
  gained a small ring beside the percentage — at 90% the ring shows an
  unmistakable 36° gap where a thin bar sliver did not.
- **The checkout page names the real price and charge date when nothing is
  due today.** A trial checkout used to headline £0.00 and never say what
  would be charged, or when.
- **The first-run screen always keeps a way forward.** The sign-in-later
  link now appears when no accounts were found or an adopt attempt failed —
  a denied Keychain prompt no longer strands the screen.
- **Buying from an outdated app asks for an update instead of failing
  quietly.** An older app can show terms the server no longer sells; the
  refusal now says what happened and what to do.

## [1.2.4] - 2026-07-30

### Fixed

- **Buy buttons no longer die after the first click.** Opening the checkout
  window once locked the paywall's double-click protection permanently, so
  closing checkout and clicking any purchase button again did nothing until
  the app restarted. The protection now releases a moment after the checkout
  window opens; a genuine double-click still cannot start two checkouts.
- **A checkout that cannot start now says so, next to the button.** In
  particular, a cockpit window left open across an app update loses its
  session token; every purchase click was refused invisibly. The refusal now
  appears where you clicked, with what to do about it.
- **The first-run window no longer counts as shown when nobody saw it.** With
  a fullscreen app in front, macOS can open the cockpit's one-time welcome
  behind everything; it then never appeared again. It now only counts as
  shown once it is actually visible, and otherwise tries again next launch.
- **The menu bar's adopt list tells identical sign-ins apart.** The same
  account signed in from two folders showed as two indistinguishable rows;
  each row now carries its folder, like the cockpit already did.
- **The checkout page looks like part of the product.** The wrapper around
  the payment form previously rendered unstyled.

## [1.2.3] - 2026-07-29

### Fixed

- **Updating restarts the daemon — this time for real.** 1.2.2 spotted a
  left-behind daemon by reading which executable it was running, but the
  updater deletes the copy it moved aside, so by the time the new app looked
  there was no path to read and the check quietly did nothing. A daemon whose
  executable has vanished is now treated as left behind, which is precisely
  what an in-place update leaves. A daemon installed from Homebrew or built
  from source is still never restarted.

## [1.2.2] - 2026-07-28

### Fixed

- **Updating really does restart the daemon now.** 1.2.1 tried to spot a
  left-behind daemon by comparing the version it reports — but a daemon old
  enough to be stale is old enough to predate that field, so the check could
  never fire on the very update that needed it. It now looks at which
  executable the daemon is actually running. A daemon started from Homebrew
  or from source is left alone.

## [1.2.1] - 2026-07-28

### Fixed

- **The doctor no longer claims llmpilot will not start at login.** It looked
  for a launch agent *file*, but the app registers the daemon through macOS's
  own login-item service, which writes no such file — so a correctly installed
  Mac was told it was broken, and the suggested fix could not clear it. The
  check now asks launchd directly, and says "not checked" when it cannot get a
  straight answer instead of guessing.
- **Updating no longer leaves the old daemon running.** The updater replaces
  the app but not the background daemon, which is a separate service, so after
  an update the new app talked to the previous version's daemon until the next
  logout. The app now notices the mismatch and restarts it once.

### Added

- The daemon reports its own version, so anything talking to it can tell which
  build is actually answering.

## [1.2.0] - 2026-07-27

### Added

- **`llmpilot doctor`** — checks the fleet, the sign-ins on this Mac, the
  refresh budget, the daemon and the install, and reports what is wrong, what
  it could not check, and the one thing that fixes each finding. Read-only by
  proof, not promise: a full sweep writes nothing, takes no lock and spends no
  budget. Also a panel in the cockpit, served by the same engine.
- **Sign in from the app** — "Sign in with Claude" in the cockpit and the menu
  bar opens Anthropic's own hosted sign-in page in a native window. The code
  exchange happens on your Mac; llmpilot never sees your password.
- **Adopt and move** — sign-ins detected outside the fleet can be adopted as
  watched accounts or moved into the fleet: backed up first, then made
  switchable, with every partial state named. Adoption resolves accounts by
  identity, not by folder path.
- **Foreign sign-ins are kept, never lost** — switching away from an account
  llmpilot does not manage preserves that credential in a stash; adopt or
  discard it later from the cockpit or menu bar.
- **`llmpilot token add / list / copy / remove`** — long-lived headless tokens
  (the `claude setup-token` kind, for CI and headless machines) stored in your
  Keychain. Only label and dates ever touch disk; the one way a token leaves
  the Keychain is an explicit `token copy` to the clipboard, and the output
  says so.
- **First run** — the app starts the daemon on first launch with zero clicks,
  opens the cockpit, and offers the Claude sign-ins already on the Mac.

### Changed

- **No background token-refresh loop, ever.** An earlier build refreshed idle
  logins on a timer; that is gone. llmpilot refreshes a login only when
  something needs it — about 10 minutes before a planned switch, when the
  autopilot revives a stale account, or when you sign in from the app — capped
  at 2 attempts per account per rolling 24 hours, with a global 24-hour pause
  after any rate-limit answer from the token endpoint.
- **Stale reads stale.** A login llmpilot cannot currently read is frozen at
  its last-known numbers and marked, on every surface, until a switch, a
  revive or a re-login proves it live again.
- **The autopilot revives honestly.** A stale account is only offered as a
  switch target after a refresh proves it live, and unattended refreshes
  always leave one budget slot for your own switch.
- **Usage polling is budgeted** — a steady 3-minute cadence with a hard cap of
  28 requests per account per rolling hour, backing off on rate limits.
- **Switching is hardened end-to-end** — the outgoing credential is classified
  by identity under the lock, config writes are compare-and-swap, every step
  can roll back, and an interrupted switch is recoverable from its journal.

### Fixed

- The statusline no longer shows the previous account's limits after a switch
  — its floor is bound to the session identity.
- The menu bar and cockpit decode every daemon state, including the empty
  fresh-install state.

### Security

- The docs now match shipped behavior: SECURITY.md lists every request
  llmpilot itself makes — including the embedded sign-in and checkout pages —
  and the real refresh triggers. The CLI and daemon perform no update check;
  updates are Sparkle in the menu bar app only, against GitHub.

## [1.0.1] - 2026-07-22

### Added

- The brand mark, everywhere: app icon, menu bar, cockpit, site.
- A styled DMG as the website download.

### Fixed

- The bundled daemon reports the release version.

## [1.0.0] - 2026-07-18

Initial public release: live usage for every account, lock-first switching,
window scheduling, the cockpit, the menu bar app, the statusline, and the
one-time Pro autopilot.

[1.9.0]: https://github.com/alicicek/llmpilot/compare/v1.7.1...v1.9.0
[1.6.0]: https://github.com/alicicek/llmpilot/compare/v1.5.2...v1.6.0
[1.5.2]: https://github.com/alicicek/llmpilot/compare/v1.5.1...v1.5.2
[1.5.1]: https://github.com/alicicek/llmpilot/compare/v1.5.0...v1.5.1
[1.5.0]: https://github.com/alicicek/llmpilot/compare/v1.4.1...v1.5.0
[1.4.1]: https://github.com/alicicek/llmpilot/compare/v1.4.0...v1.4.1
[1.4.0]: https://github.com/alicicek/llmpilot/compare/v1.3.6...v1.4.0
[1.3.6]: https://github.com/alicicek/llmpilot/compare/v1.3.5...v1.3.6
[1.3.5]: https://github.com/alicicek/llmpilot/compare/v1.3.4...v1.3.5
[1.3.4]: https://github.com/alicicek/llmpilot/compare/v1.3.3...v1.3.4
[1.3.3]: https://github.com/alicicek/llmpilot/compare/v1.3.2...v1.3.3
[1.3.2]: https://github.com/alicicek/llmpilot/compare/v1.3.1...v1.3.2
[1.3.1]: https://github.com/alicicek/llmpilot/compare/v1.3.0...v1.3.1
[1.3.0]: https://github.com/alicicek/llmpilot/compare/v1.2.3...v1.3.0
[1.2.3]: https://github.com/alicicek/llmpilot/compare/v1.2.2...v1.2.3
[1.2.2]: https://github.com/alicicek/llmpilot/compare/v1.2.1...v1.2.2
[1.2.1]: https://github.com/alicicek/llmpilot/compare/v1.2.0...v1.2.1
[1.2.0]: https://github.com/alicicek/llmpilot/compare/v1.0.1...v1.2.0
[1.0.1]: https://github.com/alicicek/llmpilot/compare/v1.0.0...v1.0.1
[1.0.0]: https://github.com/alicicek/llmpilot/releases/tag/v1.0.0
