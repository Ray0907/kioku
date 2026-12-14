# Changelog

## v0.16.6 - 2026-12-14

### Changed
- TUI: the footer sits on a tinted bar with `enter` as the single highlighted primary action and unboxed secondary keys; empty results hide `resume` and `outline`, and full-screen mode shows `v split`.
- TUI: the left `▎` focus rail aligns at column 0 across the search bar, result list and transcript; while the search box has focus, the transcript demotes its selection band to a quiet `›`, and selected hits keep their `✱` marker.
- TUI: the `h` highlight and `d` date-range prompts share the search bar's tinted surface and `▎` focus indicator, with muted right-aligned hints.
- TUI: the `?` help popup carries a `Shortcuts` title in its top frame, inline section dividers, wider column spacing and a four-column `Agents` legend.
- TUI: empty-result headings use primary bold text with more specific wording for single-term and agent-filtered queries, and grouped sibling rows leave the project column blank.
- TUI: dark-mode `muted` and `dim` tones are slightly brighter for contrast, highlight chips use matching foreground colours, and expanding tool output (`t`) shows `tools` in the transcript title.

## v0.16.5 - 2026-12-09

### Fixed
- The index no longer grows far past its content. When a session was re-read (an Antigravity, Hermes, OpenCode or Cursor session after any change, or a file whose modification time changed without growing), kioku deleted and reinserted every message, and each round left dead entries in the full-text index. A re-read now keeps the leading messages that are unchanged and replaces only the rest. On a 77,000-message index, touching every source reinserted 76,876 messages before and 2 after.
- An existing index is compacted once on first run (FTS5 `optimize`, then VACUUM), and `kioku index --rebuild` now compacts too. The index moves to schema version 8. On that same index the file went from 277 MB to 76 MB in about 3 seconds, with the same search results.

### Changed
- Message and session row ids in the index now stay the same when a session is re-read. Refs and cursors are unaffected: they never used these ids.

### Upgrade notes
- The first run after upgrading holds the index's write lock while it compacts (about 3 seconds on a 277 MB index) and needs free disk space of about the index's size. Another kioku process that writes during that time waits up to 5 seconds.
- Restart any kioku MCP server that was started before the upgrade. An older kioku can still open the index, but it reinserts whole sessions again.

## v0.16.4 - 2026-12-05

### Changed
- Search for a word that ends in a CJK character is faster. The query no longer adds a prefix `*` to such a word, because the `cjk unigram 1` index already holds the final character at the same position. Results, ranks and snippets are the same. On a 65,000-message index, 14 common two-character words took 1.17 ms (median) before and 0.53 ms after.

## v0.16.3 - 2026-11-27

### Fixed
- CI: the views end-to-end check compared against a commit that no longer exists and expected the old range header; it now uses v0.15.3 and the range chip. v0.16.2 failed its release build on it.

## v0.16.2 - 2026-11-27

### Fixed
- CI: two TUI end-to-end checks still expected the pre-0.16 layout; updated them. v0.16.1 failed its release build on them.

## v0.16.1 - 2026-11-27

### Fixed
- Release build: the v0.16.0 tag was missing the TUI filter-chip source, so CI and release builds failed to compile. v0.16.1 adds it.

## v0.16.0 - 2026-11-27

### Changed
- TUI: filters and highlights show as removable chips below the search box; `p` scopes to the current project or clears an active project filter.
- TUI: results are grouped by session, with matching messages listed under their session row.
- TUI: the search box shows clearer focus, and `?` types into a focused query and opens the key list from results.
- TUI: the transcript is tighter and `n`/`N` step through hits with a `hit N/M` count in the title.
- TUI: the `?` popup uses two columns from 71 columns wide and one below, and fully covers the transcript scrollbar behind it.

## v0.15.3 - 2026-11-20

### Changed
- TUI: the fold row between messages reads `⋯ N steps` in the quiet text colour; the `O shows all` hint is gone because the footer already lists `O outline`.

## v0.15.2 - 2026-11-20

### Changed
- TUI: hit words are highlighted on a tinted background instead of underlined; the curly underline read as noise on long result lists.
- TUI: result snippets stop two columns earlier, leaving a clear gutter before the project column.
- TUI: typing no longer flashes the screen: the preview stays until the new results arrive, old rows dim only when a query runs longer than 250 ms, and only the last keystroke starts a search.
- TUI: in the outline, messages that are neither selected nor a hit stop after three lines (a `…` marks the cut); the selected message and hits stay whole.
- TUI: the preview title shows how far through the session you are as a percentage of its text, instead of `result N of M`.
- TUI: a tall window gives the result list half of its height.

## v0.15.1 - 2026-11-20

### Fixed
- TUI: the `?` help popup no longer has empty separator rows that rendered as dark bands in some terminals; it is one solid surface.

## v0.15.0 - 2026-11-20

### Changed
- TUI: the `?` help popup is easier to scan: group titles in the accent colour, keys in bold, descriptions muted, groups separated, and the screen behind it dimmed so only the popup reads as active.
- TUI: the popup opens over three short frames instead of appearing at once.

## v0.14.0 - 2026-11-20

### Added
- TUI: the terminal tab is titled `kioku · <query> · N hits`, so several kioku panes stay apart.
- TUI: first-run indexing is mirrored in the terminal's own progress indicator (tab or dock) in terminals that support it.
- TUI: with `KIOKU_SYNC_EVERY` set, the timed sync pauses while the window is in the background and runs once when it regains focus.
- TUI: `y` also copies through the terminal (OSC 52), so it works over SSH and inside multiplexers without a system clipboard tool.

### Changed
- TUI: `?` opens the key help as a centred popup over the current screen instead of replacing it. The results and preview stay in place behind it; any key or a click outside closes it.
- TUI: the project name in the preview title is the clickable directory link in every case, not only when the title has no topic.

## v0.13.1 - 2026-11-19

### Added
- TUI moved to Bubble Tea v2 and Lip Gloss v2 (native terminal cursor for IME, bracketed paste, dark/light detection). New: session topics in the browse list and preview header, `O` outline, `ctrl+f` to jump to search from anywhere, a reading width capped at 84 cells with unfocused zones dimmed, a draggable title-bar splitter, and a one-cell hit-map rail with click-to-jump and drag-to-scrub.
- TUI query box has a caret: `left`/`right` (`ctrl+b`/`ctrl+f`), `home`/`end` (`ctrl+a`/`ctrl+e`), `alt+left`/`alt+right` to jump a word (Latin or CJK), `delete` to delete forward. Typing and paste insert at the caret; `backspace`, `ctrl+w` and `ctrl+u` act before the caret. The terminal cursor follows the caret and the query scrolls to keep it visible.
- TUI query history: `up` in an empty query recalls the previous query and `up`/`down` walk the history. It is saved to a `history` file next to the index (up to 100 queries, consecutive duplicates dropped).
- TUI: an empty result lists only the hints that apply (drop a word, remove quotes or a `-word`, `D`/`d` for the date range, `p` for the project scope, `tab` for all agents).
- TUI: the session directory in the preview title is a clickable `file://` link in terminals that support OSC 8.

### Changed
- TUI: hit words use a curly underline in the hit colour instead of sharing the selection's colours. The light theme's muted and dim text and the dark theme's dim text were darkened or lightened to stay readable on the selected row.
- TUI: while a new query runs, the previous results stay on screen, dimmed, and the selection stays on the same message (or session) when it is still listed.

## v0.12.0 - 2026-11-15

### Changed
- The index stores an integer session id in each message instead of repeating the session's text key. On a 400 MB index this made the file about 32 percent smaller and `kioku stats` about twice as fast. An existing index is converted in place on first run (a few seconds, no source is re-read), then runs VACUUM. The index moves to schema version 7; an older kioku cannot open a converted index and exits with `no such column: session_uid` without changing the file, so restart any kioku MCP server that was running during the upgrade.
- Sessions whose first user message starts with `<!-- backpass:` are treated as automated, like review prompts: they are left out of search, `--sessions`, the TUI, totals and facets. `--include-automated` (MCP `include_automated`) brings them back; `show` still opens them. Existing sessions are classified again once on first run.
- With no query, `--json`, `--sessions` and `--facets` pages are built from the session list instead of scanning every message, so they return in tens of milliseconds on a large index instead of one second or more.

## v0.11.0 - 2026-11-12

### Added
- `--model TEXT` (MCP `kioku_search` and `kioku_sessions` `model`) keeps only sessions whose model name contains the text, ignoring case. It applies to search, `--sessions`, counts, facets, paging and `kioku stats`.
- `--here` limits search, `--sessions`, counts, facets, paging and `kioku stats` to the current project: the nearest parent directory that holds a `.git` entry, or the working directory when there is none. The home directory and `/` are rejected. MCP `kioku_search` and `kioku_sessions` take `cwd` for the same scope. In the TUI, `p` turns the scope on and off and the header shows the project name while it is on.
- `kioku mcp install [agent...] [--yes] [--dry-run]` registers the kioku MCP server with Claude Code, Codex, Pi and Grok through each agent's own `mcp add` command. With no agent named it uses every known agent on `PATH` and asks once before running.
- Hermes Agent sessions are indexed (harness `hermes`) from `KIOKU_HERMES_DB`, `$HERMES_HOME/state.db` or `~/.hermes/state.db`, read-only. Only sessions that have a working directory and no parent session are indexed, so gateway chats, scheduled jobs and subagents are left out. Resume runs `hermes --resume <id>`.

### Changed
- One-shot text and `--json` pages, `--sessions` topics, `kioku show`, `kioku context` and every MCP tool result now replace recognised credentials with `****`: PEM private keys, `Authorization: Bearer` tokens, `sk-` keys, GitHub, Slack and Stripe live tokens, AWS access key ids, Google API keys and JSON Web Tokens. `--no-redact` turns this off for one CLI run; MCP has no way to turn it off. The TUI, the index and `kioku stats` are unchanged.

## v0.10.4 - 2026-11-12

### Security
- Built with Go 1.26.11, which fixes 25 standard-library vulnerabilities reported by `govulncheck` (`net/http`, `crypto/tls`, `crypto/x509`, `archive/tar` and others) that `kioku update` could reach. `golang.org/x/text` and `golang.org/x/sys` are updated to their fixed versions. `govulncheck` now reports none.

## v0.10.3 - 2026-11-11

### Changed
- fts5-cjk now comes from its Go module (`github.com/Ray0907/fts5-cjk` v0.3.0) instead of a copied `cjk.c`; update it with `go get github.com/Ray0907/fts5-cjk@latest`. The tokenizer handles run-edge characters and kana and Hangul composition differently, so the index moves to schema version 5 and rebuilds once on first run.

## v0.10.2 - 2026-11-11

v0.10.0 and v0.10.1 were tagged but not published: the new CI test gate failed, first because the e2e suite ran with `CI` set (which turns off TUI colors), then because shared runners missed the local 200 ms latency budget. The suite now unsets `CI`, and CI uses a 600 ms budget (`KIOKU_E2E_P95_MS`). v0.10.2 contains all of the changes below.

### Added
- `--role user|asst|tool` (a comma list is allowed; MCP `kioku_search` `role`) limits search, `--sessions`, counts, facets and paging to those message roles. An invalid role is an error.
- `kioku show <ref> --outline` and MCP `kioku_show` `outline: true` return each user message with the complete final assistant reply of its turn and skip tool rows. MCP `kioku_show` also takes `limit` (default 10, at most 100).
- MCP `kioku_context` returns the same text as `kioku context`, so agents without the SessionStart hook can ask for it. Index failures are reported as tool errors.
- TUI: PgDn / PgUp scroll the transcript by a page and the mouse wheel over it moves three lines, so a message taller than the pane can be read to its end. Ctrl-W deletes the previous word in the query (CJK runs stay whole).
- CI runs `go vet`, the unit tests and all three e2e suites on every push and pull request; the release workflow runs them before building.

### Changed
- Sessions whose first user message starts with an automated review prompt (`Review this change`, `# Review Guidelines`) are left out of search, `--sessions`, the TUI, totals and facets. `--include-automated` (MCP `include_automated`) brings them back; `show` still opens them. The index moves to schema version 4 and rebuilds once on first run, then runs VACUUM to return free pages.
- TUI: when a search matches more than the 300 loaded rows, the header reads `300 of N messages · S sessions`.
- TUI: the help screen lists every key, including `d` / `D`, and its footer names the keys that close it.
- `kioku doctor` shows how many Antigravity sessions were skipped and the first error. It reads them from private snapshots and never writes to the source stores.
- Agent CLI and MCP documentation moved from the README to `docs/agents.md`.

### Fixed
- TUI: an empty query with a date range never finished on a large index and kept showing stale rows. The range now filters each session's last message, the same as the CLI, and the TUI and CLI build their search SQL from the same code.
- TUI: source warnings from a background sync were printed to stderr and pushed the screen up. They now appear only in `kioku index` output.

## v0.9.1 - 2026-11-06

### Fixed
- TUI: the space key was dropped in the query and in the highlight and range prompts, so `abc def` could not be typed.

## v0.9.0 - 2026-11-06

### Changed
- TUI: the query bar sits on a tinted band, agent glyphs take a per-harness colour (red stays for hits), and unselected rows dim the project. The list selection band shows only while focus is in the list; with the cursor in the query box the selected row keeps a quiet `›`. Transcript messages are separated by a blank line and marked by a speaker rule (`┃` you, `│` asst). Footer keys render as caps.
- TUI: list snippets drop leading bullets, heading marks, bold markers and table pipes (display only).

### Added
- TUI: `t` unfolds or folds tool output. Tool messages are folded to one line with a `(+N lines)` count unless selected or matching the query.

## v0.8.0 - 2026-11-02

### Changed
- `stats` is now a subcommand like `doctor` and `context`, so a bare `kioku stats` no longer searches for that word; use `kioku -- stats` or `kioku '"stats"'`.

### Added
- `--since` / `--until` (CLI) and `since` / `until` (MCP `kioku_search`, `kioku_sessions`) limit a search to a date range. Values are `YYYY-MM-DD`, RFC3339, `Nd`, `Nw`, `today` or `yesterday` in local time; a date as `--until` covers that whole day. An explicit range replaces the 7-day window for short Latin prefixes. Invalid values and `--since` after `--until` are errors. On a terminal these flags print a page instead of opening the TUI; set the TUI's range with `d`.
- `--facets` / `facets`: hit counts per project, harness and week (local time, Monday start, so a week bucket matches the same `--since`/`--until` dates) for the same search, so an agent can narrow the next query. `--sessions` returns project and harness counts. Lists past 20 projects or 52 weeks are summed into an `(other)` entry, so counts always add up to the total. Off by default.
- `--max-per-session N` / `max_per_session`: keep at most N hits of each session. Unlimited by default.
- `kioku show <ref> --format md` prints the same window as Markdown (heading, metadata, resume command, each message quoted, the hit marked) for pasting into an issue or PR. Text and `--json` output are unchanged. `--format` other than `text` or `md`, or `md` with `--json` or outside `show`, is an error.
- `kioku stats [--since D] [--until D] [-p NAME] [--harness H] [--json]`: sessions, messages and last active time per harness and per project, with a total line. Counts only messages inside the range (same `--since`/`--until` rules as search) and kioku's own tool calls are left out. Projects past 20 are summed into `(other)`.
- TUI: `d` (in the results) asks for a date range as `since..until`, e.g. `7d`, `yesterday` or `2026-10-01..2026-10-07`; either side may be empty and a lone value is a `since`. Values mean what they mean for `--since`/`--until` (local time, a date as the end covers that whole day, and an explicit range replaces the short-prefix window). The header shows the active range, `D` or an empty value clears it, and an invalid value keeps the current range and says why. Empty results in a range say so.
- `test/range_e2e.sh` checks these features and compares default output with v0.7.0; it writes `test/range-e2e-result.json`.
- `test/views_e2e.sh` checks `show --format md` against the previous commit's text and JSON output, `stats` against a direct count of the index, and the TUI range in a tmux session on the demo home (its counts must equal the CLI's for the same range, in two time zones); it writes `test/views-e2e-result.json`.

## v0.7.0 - 2026-10-24

### Added
- Antigravity CLI (`agy`) sessions are indexed and searchable with `--harness agy`; resume runs `agy --conversation <id>`.
- `kioku context`: prints where your agents left off in the current project (up to 5 sessions from the last 14 days, each with its last question and the first line of its last reply; every agent gets its latest session in first). Prints nothing when there is no history. The Claude Code plugin runs it from a SessionStart hook (`startup|clear`) so a new session starts knowing the project's recent work. Sessions another agent opened to review a change are left out.

## v0.6.0 - 2026-10-13

### Added
- `o` supports terminal editors (vim, nvim, vi, nano, hx, helix, micro, kak) when named by `KIOKU_EDITOR` or `VISUAL`, suspending the TUI until they exit; terminal editors are not auto-detected.
- `r` in the results syncs the index and re-runs the search, so sessions written while the TUI is open can be found without restarting. Optional background sync: set `KIOKU_SYNC_EVERY` (e.g. `30s`, minimum `5s`; off by default). New messages are counted in the header (`N new · r refreshes`) without moving the results; background syncs show no progress and ignore errors.

## v0.5.0 - 2026-10-12

### Added
- `kioku update [--check]`: install the latest release over the running binary. It verifies the archive against the release's `SHA256SUMS`, replaces the binary atomically, and leaves it untouched on any failure.
  Homebrew installs are pointed to `brew upgrade kioku` instead.

## v0.4.1 - 2026-10-12

### Fixed
- `kioku --version` and the MCP server info report the module version for binaries installed with `go install ...@vX.Y.Z` instead of `dev`.

## v0.4.0 - 2026-10-12

### Added
- `kioku doctor`: read-only source, index and SQLite/FTS5/CJK diagnostics, optional missing sources, JSON output and failure exit codes.
- `kioku mcp`: stdio MCP server (2025-06-18) with read-only search, sessions and show tools, compact JSON pages, cursor support and recoverable tool/protocol errors; no new dependencies.
- Claude Code plugin and marketplace packaging, using the existing kioku skill and MCP server, plus agent setup examples in the README.
- Mock-only MCP E2E coverage and a repeatable `test/mcp-e2e-result.json` artifact.

### Fixed
- The TUI keeps the current transcript while the next session loads instead of blanking it, and skips the reload when the same session under the same query is already shown, so moving the selection and re-queries after indexing no longer flicker.

## v0.3.1 - 2026-10-09

### Changed
- The transcript pane renders only the messages that reach the screen, starting from the selected one. A frame on a 140x45 terminal drops from about 6 ms to 0.8 ms (folded view) and from about 10 ms to 1 ms (full view of a long session), with the same visible output.

### Added
- `demo/record.sh` records the README demo GIF with VHS from the synthetic demo home.

## v0.3.0 - 2026-10-09

### Added
- macOS AppKit app in `app/`, targeting macOS 14 with the macOS 26 SDK: bundled Go engine, two-pane message search/conversation preview, agent counts, project filter, session mode, folded context and highlighted hits.
- Resume in a configurable terminal, copy resume command, and open project in a configurable editor. Finder-style Open With menus use Launch Services, installed known apps and an Other app picker, with persistent bundle-id choices.
- Liquid Glass chrome on macOS 26; visual-effect/solid fallbacks, live accessibility modes, mouse-down feedback, cancellable searches, 30 ms debounce, stale-while-revalidate results and interruptible, critically damped layer transitions.
- XCUITest-only app E2E suite: fixture HOME, launch recorder stubs, search/filter/order/preview/copy/resume checks, preference persistence, race/held-arrow/budget checks and accessibility-mode screenshots.
- JSON `resume_argv`, UTF-16 `highlights`, and conversation-message `matches` metadata, reusing Go query/display logic.

### Changed
- Minimal TUI layout: a single-color palette (text, gray, red for hits only), a one-cell agent mark at the start of each row (`✻` claude, `◇` codex, `π` pi, `✕` grok, `▢` opencode, `↖` cursor), project and age columns, and no rules, color bands or dimming.
- The detail pane has a tinted title bar showing the agent, project, date, path and `result N of M · K hits here`. The messages before and after each hit appear as gray context, and the rest fold into `⋯ N hidden · v shows all`.
- Hit words are bold, red and underlined on every row, not only the selected one.
- The footer shows five keys in results mode and four while searching; the `?` help lists the agent marks.
- `Makefile` pins the macOS 26 SDK when it is installed, because the macOS 27 command line tools SDK breaks the cgo link.

### Fixed
- Quote unsafe resume arguments and preserve raw JSON cwd paths; shell quoting preserves non-printing characters without changing ordinary text command formatting.

## v0.2.0 - 2026-10-03

### Added
- Linux support (arm64 and amd64), with `xdg-open` for projects and `wl-copy`/`xclip`/`xsel` for clipboard access.
- Index Grok (`~/.grok/sessions`), OpenCode (SQLite, v1 and v2 layouts, read-only) and Cursor CLI (`~/.cursor/chats`) sessions. Filter with `--harness grok|opencode|cursor`; `tab` in the TUI cycles them.
- `--include-self` to include kioku's own tool calls and results, which are now hidden from search by default.
- Native config directories are honored: `CLAUDE_CONFIG_DIR`, `CODEX_HOME`, `PI_CODING_AGENT_DIR`. `KIOKU_*_DIR` still wins; new `KIOKU_GROK_DIR`, `KIOKU_OPENCODE_DB`, `KIOKU_CURSOR_DIR`.

### Changed
- A missing explicit source root now indexes nothing for that harness instead of falling back to its default.
- Existing indexes are reparsed once to mark kioku's own tool calls.

### Known limits
- Grok has no resume flag: `resume:` prints `cd <cwd>` only.
- Cursor CLI message order is approximate (rowid), and a session whose `store.db` disappears keeps its cached messages.

## v0.1.3
See the [release notes](https://github.com/Ray0907/kioku/releases/tag/v0.1.3).
