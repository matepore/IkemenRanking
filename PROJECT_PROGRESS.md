# IkemenRanking — Project Progress & Handoff

> Living project record. Update this document in the same commit as every
> meaningful code, configuration, test, or documentation change. Its purpose is
> to let work continue in a new ChatGPT conversation without relying on the
> previous chat transcript.

## 1. Project overview

**IkemenRanking** is a Windows desktop application that automates CPU-versus-CPU
fights in Ikemen GO and builds a persistent global character ranking from the
results.

The intended end-user experience is a portable Windows executable. End users
should not need to install Go, Python, SQLite, or another runtime. The
application uses Fyne for its desktop UI and a pure-Go SQLite driver for
persistence.

- Repository: https://github.com/matepore/IkemenRanking
- Default integration branch: `main`
- Main language: Go (module targets Go 1.22)
- UI language: English
- Primary development environment: Windows / PowerShell
- Local working directory: `C:\Otros\Repositorios\IkemenRanking`

## 2. Product goals and constraints

1. Discover a user's Ikemen GO installation and executable.
2. Read available characters and stages from the installation's
   `data/select.def`.
3. Let the user select the participants for a round-robin tournament.
4. Run CPU-versus-CPU matches with configurable AI level, rounds to win,
   stage, and game speed.
5. Run sequential round-robin tournaments over selected characters.
6. Persist results locally so rankings survive application restarts and
   subsequent tournament runs.
7. Maintain one cumulative global ranking, not separate tournament rankings.
8. Export a self-contained HTML report and CSV data.
9. Support multiple Ikemen GO generations where their command-line or log
   interfaces differ.
10. Keep the UI in English and keep game integration/domain logic independent
    from Fyne.

## 3. Technology and package architecture

| Area | Implementation |
|---|---|
| Language | Go 1.22+ |
| Desktop UI | Fyne v2.6.3 |
| Database | SQLite via `modernc.org/sqlite` v1.34.5 (pure Go) |
| Application entry point | `cmd/ikemen-ranking` |
| App orchestration | `internal/app` |
| UI | `internal/ui` |
| Ikemen GO integration | `internal/ikemen` |
| Tournament generation/execution | `internal/tournament` |
| Ranking calculations | `internal/ranking` |
| Persistence and exports | `internal/storage` |

The UI is a presentation layer. Tournament rules, ranking calculations,
persistence, and Ikemen GO integration should remain testable without importing
Fyne.

See [docs/architecture.md](docs/architecture.md) for the current architecture
notes.

## 4. User-facing functionality implemented

### Installation and content discovery

- Select an Ikemen GO installation directory and executable independently of
  the executable's filename.
- Keep the installation directory as the launched process working directory so
  the engine can resolve its relative resources.
- Read the `[Characters]` section of `data/select.def`.
- Ignore comments, blank lines, random-select entries, and case-insensitive
  duplicate character identifiers.
- Read stage entries from `[ExtraStages]`, preserving order and removing
  duplicates.
- Do not modify the user's Ikemen GO installation files.

### Match and tournament execution

- Configurable AI level and rounds to win.
- Stage selection, including a Random option.
- Configurable game speed, with the available options adapted to the detected
  Ikemen GO command-line convention.
- Sequential round-robin tournament: each unique unordered pair is played once
  per tournament run.
- Tournament progress reporting.
- Pause, resume, and cancel controls. Pause takes effect between fights;
  cancelling preserves already persisted results.
- Previously completed matchups are skipped by default. A replay option allows
  them to be run again; a successful replay replaces the stored result.

### Global ranking rules

The ranking is global across all characters that have participated in any
saved fight. It is not reset between tournaments.

- One point for the current winning result of a unique unordered matchup.
- A loss awards no points.
- A draw awards no points.
- Each unordered pair contributes at most one point in total.
- Replaying a matchup replaces its previous result. If the winner changes, the
  previous winner loses that point and the new winner receives it.
- Replaying a matchup with the same winner does not add another point.
- A draw means neither character receives a point for that matchup.
- Characters tied on points share the same competition position. Original
  participant order is retained as a stable display order.

### Persistence and exports

SQLite is the source of truth. The database is stored under `results/` beside
the application executable, using the filename `ikemen-ranking.db`.

Exports are also written under `results/`:

- `ikemen-ranking-report.html`
- `ikemen-ranking-matches.csv`
- `ikemen-ranking-standings.csv`

The HTML report is self-contained and uses a dark esports-style design. The
global ranking and exports are refreshed after completed fights so saved
results are reflected without waiting for another tournament run.

## 5. Ikemen GO compatibility

### Game speed conventions

Ikemen GO has used two different `-speed` conventions:

| Engine generation | Normal speed | Faster options | Detection |
|---|---:|---|---|
| Legacy releases (e.g. v0.99.0) | 100% | 110% through 200% | Inspect `external/script/main.lua` for the percentage-based implementation |
| v1.0.0+ / current develop | 0 | +1 through +9 | Inspect `external/script/main.lua` for the step-based implementation |

The application inspects the actual Lua implementation instead of trusting only
version metadata. This supports custom builds whose version string may not
reliably identify the implementation.

### Match-log formats

**Legacy format:** separate scalar fields:

```text
[p1wins] => 0
[p2wins] => 2
[draws] => 0
```

**Current format:** a `Wins` table, where array index 1 is P1 and index 2 is P2. Real Nightly output capitalizes keys such as `Draws` and `Wins`; the parser matches field names case-insensitively:

```text
["draws"] => 1
["wins"] => table: 0x123456 {
  [1] => 1
  [2] => 2
}
```

The current format follows the upstream `StatsMatch.Wins [2]int32` definition
and the Lua `main.f_printTable(getGameStats().Matches[matchNo()], ...)` log
writer. The parser normalizes both formats to the same internal
`MatchResult`. It reads indices only from the `wins` table, not from nested
round score tables. Missing or malformed required win counters remain errors;
they must never be silently treated as draws.

Relevant upstream implementation references:

- https://github.com/ikemen-engine/Ikemen-GO/blob/develop/src/stats.go
- https://github.com/ikemen-engine/Ikemen-GO/blob/develop/src/script.go
- https://github.com/ikemen-engine/Ikemen-GO/blob/develop/external/script/main.lua

## 6. Important implementation decisions

- Detect engine behavior from the installed scripts where practical, rather
  than relying solely on version labels.
- Keep version-specific parsing/adaptation inside `internal/ikemen`.
- Normalize engine-specific results into a stable application-level model.
- Do not make tournament, ranking, storage, or UI code understand individual
  Ikemen GO log formats.
- Preserve strict validation: unknown or incomplete formats should produce a
  useful error instead of corrupting ranking data.
- SQLite stores the latest result for each normalized unordered pair; it does
  not store tournament history.
- Keep the portable end-user distribution free from external runtime
  dependencies.

## 7. Manual verification reported by the user

The user has manually confirmed the following behavior:

- Installation discovery and loading characters/stages work.
- Character selection works.
- Individual CPU-vs-CPU matches work with the user's legacy Ikemen GO version.
- Sequential tournament execution works.
- SQLite persistence survives application restarts.
- The global ranking is correct and cumulative across tournament runs.
- HTML and CSV exports work.
- The HTML report's visual design is satisfactory.
- The UI scrolling and fixed-height character selection behavior work.
- Legacy speed detection and speed selection work.
- Current Nightly speed detection and speed selection work.

**Nightly match-log issue:** the fight completed but the previous parser failed
because it required legacy `p1wins` / `p2wins` fields. The parser has now been
extended to accept the current `wins[1]` / `wins[2]` representation as well.
Automated tests were added for both formats and malformed/incomplete data.
The user supplied the real Nightly log. It uses capitalized keys `Draws` and `Wins`, with `Wins[1] = 2` and `Wins[2] = 0`. The earlier parser expected lowercase key names, explaining why it did not recognize the table. The parser now matches field names case-insensitively, with a regression test for Nightly capitalization and nested round data. A prior change also preserves failed logs and adds an opt-in checkbox to retry unexpected engine process exits up to three times; parser errors and cancellations are not retried.

## 8. Test and build workflow

Run the complete Go test suite from the repository root:

```powershell
go test ./...
```

Previously, the user reported that `go test ./...` passed across all packages
after the global-ranking and speed-compatibility work. The current match-log
compatibility changes have not yet been executed in a local Go environment by
the assistant; do not assume the new tests pass until run.

Build command:

```powershell
go build -o bin/ikemen-ranking.exe ./cmd/ikemen-ranking
```

Do not claim a test or build passed unless it was actually run. Automated tests
cannot replace the user's manual verification against their installed legacy
and Nightly engine builds.

## 9. Commit history and milestones

The following commits are known from the project work:

| Commit | Change |
|---|---|
| `5d5fa269938dccfe12ae51d7ce347ed68f972e15` | Global ranking based on all saved matchups |
| `eba2a0b23d8c280f3da8ac4f453f37ce238a590e` | Refresh global ranking after every completed fight |
| `095e8c2155755bd10cc1a8576efa4faea8b2b8c0` | Detect Ikemen GO game speed compatibility |
| `bb64849a2d6a295c117ea174a8aa7a908b6cbb76` | Support legacy and current Ikemen GO match-log formats; add regression tests and project handoff documentation |
| `a5bcc727283664d90976cf6d28719317492ffa83` | Correct Go/RE2 regular-expression syntax in the match-log parser |
| `bbcf128eade5ce0e6a325050cf4843e4f31c77ce` | Fix capture-group selection for the optional draws counter |

**Follow-up after user's test report:** the first user-run `go test ./...`
identified a capture-group indexing bug in the optional `draws` field: after
making the expression Go/RE2-compatible, the key name was capture group 1 and
the numeric value was capture group 2. The parser now converts the final capture
group for that expression, and a regression test covers both quoted and
unquoted `draws` keys. The regression fixtures use actual newline characters
so the multiline parser behavior is exercised. This correction is committed
but still requires a fresh local `go test ./...` run from the user.

## 10. Current status and next steps

### Immediate next steps

1. Build and run `go test ./...` after the diagnostic-log and crash-retry changes.
2. Run one Nightly fight. If parsing fails, the error will include the preserved log path; share that file so the parser can be fixed against the actual output.
3. Verify that enabling the crash-retry checkbox retries an unexpected non-zero Ikemen GO process exit, up to three additional attempts.
4. Confirm that disabling the checkbox preserves the previous fail-fast behavior, and that parser errors are not retried.
5. Run a legacy-engine fight to check for regressions.

### Compatibility audit to follow

The user wants the application to accommodate behavioral changes across
Ikemen GO development versions. Continue auditing integration points
systematically, prioritizing evidence-backed differences:

1. Match result/log output (current change).
2. Command-line argument names and semantics.
3. Character and stage selection conventions.
4. Match configuration and game launch behavior.
5. Any future engine-side API changes that affect the app.

Do not speculate that a particular interface changed without checking the
relevant source or reproducing the behavior. Prefer capability/format detection
over version checks when the implementation can be inspected reliably.

## 11. Handoff instructions for a future conversation

When continuing this project in a new chat:

1. Read this entire `PROJECT_PROGRESS.md` first.
2. Work on the active approved feature branch; do not commit directly to `main`.
3. Fetch the current branch head before any GitHub write. Never overwrite
   changes made since the last known commit.
4. Inspect the current repository files before editing; this document is a
   handoff aid, not a substitute for source code.
5. Preserve the global ranking rules and existing SQLite data model unless the
   user explicitly changes the requirements.
6. Keep the UI text in English.
7. Update this document in the same commit as every code/configuration/test/doc
   change. Record the commit SHA, summary, files changed, and actual test/build
   results. Clearly distinguish automated verification from manual checks
   performed by the user. Because a commit cannot include its own SHA, record
   its SHA in the next progress-document update.
8. After a commit, verify the branch ref and inspect the resulting commit diff.

This file should remain concise enough to navigate but detailed enough to
recover decisions, constraints, current state, and the next concrete actions.


### Pending change in this work session

- Preserve the generated match log when reading or parsing fails and include its path in the error, instead of deleting the evidence unconditionally.
- Add a checkbox shared by single-match tests and tournaments to retry unexpected non-zero Ikemen GO process exits up to three times (four total attempts). Intermediate crash logs are discarded; the final failed attempt keeps its log. Match-log parsing errors and cancellation are not retried.
- This change is not considered verified until the user runs the full Go test suite and performs a Nightly test.


### Nightly log fixture follow-up

- Actual user-provided Nightly output uses capitalized `Draws` and `Wins` keys. The previous parser's case-sensitive lowercase patterns missed the `Wins` table and incorrectly fell back to the legacy `p1wins` error.
- Updated key matching to be case-insensitive and added a regression test with the real capitalization, `Wins[1] = 2`, `Wins[2] = 0`, and nested round score data.
- Expected parsed result for the supplied log: P1 wins 2, P2 wins 0, draws 0.


## 12. Graphite & Crimson UI refresh

- Approved visual direction: Graphite & Crimson, balanced crimson accent.
- Implementation branch: `feature/graphite-theme`, created from `main` at `7e1d703062fcaee104988e3790a93c886166aa03`.
- Added a custom Fyne theme with graphite backgrounds, muted text, crimson primary/focus states, and semantic success/warning/error colors.
- Added a reusable section-card helper and grouped the main window into distinct installation, character-selection, character-roster, match-configuration, tournament-settings, and tournament-execution panels.
- Applied the custom theme at application startup. The existing vertically scrollable single-window workflow is retained.
- No tournament, ranking, persistence, export, or Ikemen GO integration logic was intentionally changed.
- Draft review: [PR #2](https://github.com/matepore/IkemenRanking/pull/2).
- Automated tests and Windows GUI build have **not** been run by the assistant in this environment. User-side visual verification is still required, particularly for card spacing, scroll behavior, and long character lists.
- Commits on this branch:
  - `b3cbb775cc3639a00480f33bef53d57fd3fcfb2f` — add Graphite & Crimson theme.
  - `711b97dbe2009c62094bf04d05ae5f1918780ddc` — add reusable section cards.
  - `10d3769fd51c98ac384dbfb33ed71ae664235d98` — apply theme at startup.
  - `b7c89004d57d3de264f5fc6810c7d566e8b4504c` — reorganize main window into section panels.
  - `f742e32c8a62335fe495575a3a4a7a9adafea416` — refine subtle hover and focus states.
  - `482bf0897579789cf85617a9ca6db9e46e9aadb8` — remove duplicate theme color entries during review.
  - `5e57bffc271f11c94be30be12426d1ba0f5a14fa` — optimize theme color lookups with a switch.
  - `70c1aebe72c52fd67b80d8e88d50e39656cd8af8` — remove duplicate title text from the header card.


## 13. Installation paths and tournament-only workflow cleanup

- Replaced installation and executable selection buttons with editable path fields, adjacent **Browse** buttons, and inline validation messages. Validation runs on Enter, on focus loss, and before a tournament starts. Invalid or empty text remains visible.
- Browse uses Fyne's built-in folder and file dialogs on both Windows and non-Windows builds. The executable picker filters to `.exe` files. The earlier third-party Windows COM dialog implementation was removed after runtime crashes.
- Moved the character count into **Character roster** and the crash-retry checkbox into **Tournament settings**.
- Removed **Run test match**, **Cancel match**, and the standalone match execution UI flow. Tournament execution, retry behavior within tournaments, ranking, persistence, and exports remain unchanged.
- An initial third-party Windows COM picker was tried, but it was removed after the user reproduced crashes during IFileOpenDialog release. The final implementation deliberately uses Fyne's built-in dialogs on all platforms; no third-party COM dialog dependency remains.
- The executable picker filters to `.exe` files.


### UI refinement commits

- `7c741560d425e17d8068fa3660573ae9b554c4f0` — replace installation buttons with editable paths and remove the single-match test UI.
- `75555c6939919cf528641a7d1cdcb931499bc356` — validate paths on submission and focus loss.
- `d0d63dd1f0f27bf77fb38aaeec6ab12cd132e0d6` — add native Windows file and folder dialogs.
- `ddc72a2ca34459d62a18f14d9d480c322ef89170` — retain Fyne dialogs as the non-Windows fallback.
- `530dbefcadb3265417e98f8b571d9544c6daa2a0` — add the native file-dialog dependency.
- `42856d03ca54c03b0c829e73cb935633c01fc753` — add dependency checksums.
- `bb4e82d45484f1740358c2697d95c222f6882303` — document the installation and tournament UI changes.


## 14. Native dialog stability and installation path layout

- The initial COM-based Windows picker implementation was removed after the user reproduced crashes in the third-party dialog library during IFileOpenDialog release.
- The final Windows implementation uses Fyne's built-in folder/file dialogs, matching the non-Windows implementation. The executable picker keeps its `.exe` extension filter.
- Installation path rows use a custom flexible layout: the entry fills the available width and Browse remains immediately adjacent, with the entry capped at 560 Fyne units.
- The user subsequently tested the Windows Browse workflow as part of the application verification.


## 15. Replace unstable Windows COM picker and constrain Browse row width

- The user reproduced a crash in go-common-file-dialog v1.2.0 while releasing IFileOpenDialog, including in the executable picker.
- Removed the third-party dialog implementation and its dependencies from the Windows UI path and module manifests.
- Windows now uses Fyne's built-in folder/file dialogs, matching the non-Windows fallback; the executable picker retains its `.exe` filter.
- Constrained the path entry to a maximum width of 560 Fyne units. Browse remains immediately after the field rather than being pushed toward the far right on wide windows.
- This is the final dialog implementation; references in earlier history to the native COM picker describe a superseded attempt.


## 16. Application icon integration

- The user-provided icon assets remain in the repository's `icon/` folder.
- The prepared 256x256 PNG is embedded in `internal/ui/app_icon.png` and assigned to both the Fyne application and its main window, so runtime icon rendering does not depend on an external file.
- The same PNG is supplied to Fyne packaging for the Windows executable's Explorer/file icon; a plain `go build` does not add that Windows resource.
- README documents the current Fyne CLI installation and the required working directory for packaging.



## 17. Use the prepared PNG for the Fyne runtime icon

- Replaced the embedded SVG runtime icon with the user-prepared `icon/icon(256x256).png` asset.
- Copied the PNG into `internal/ui/app_icon.png` so it can be embedded with Go's `go:embed` directive without crossing the package directory boundary.
- Both `application.SetIcon()` and `window.SetIcon()` continue to use the same `ui.AppIcon()` resource; no startup wiring changes were needed.
- Removed the redundant copied `internal/ui/app_icon.svg`. The original SVG and all other user-provided icon assets remain in `icon/`.
- Updated README to clarify that the prepared PNG is used for both the Fyne runtime icon and the Windows executable resource.
- User verification: the Windows Fyne packaging command completed after running it from `cmd/ikemen-ranking`, and the user confirmed that the runtime window icon now renders correctly.
- Automated Go tests have not yet been reported for the final branch state.


## 18. Merge preparation audit

- Compared `feature/graphite-theme` with `main`: the feature branch is 29 commits ahead and 0 commits behind; the merge base is the current `main` head.
- The existing pull request is [PR #2](https://github.com/matepore/IkemenRanking/pull/2). Its scope and verification notes are being aligned with the final implementation; it remains a draft until the automated Go test suite is confirmed.
- Corrected README statements that still described the removed single-match test UI and the superseded Fyne CLI/package invocation.
- Corrected the dialog history to describe the final Fyne picker implementation rather than the abandoned COM picker.
- Windows packaging and runtime icon appearance were confirmed by the user. The final `go test ./...` result is still pending; do not mark the PR ready to merge until it is reported.


## 19. Single-elimination brackets and multiple tournament windows

- Added single-elimination bracket generation, round-by-round execution, winner advancement, bye handling, persistence after each completed match, and a standalone HTML bracket report.
- Added durable bracket snapshots containing both the bracket and its original run configuration. Interrupted brackets can be resumed from **Saved tournaments** without redrawing or replaying completed matches.
- Added bracket-state round-trip tests and installation execution-coordination tests.
- Added **New tournament window**. Each window owns its participant selection, settings, progress display, pause/cancel controls, and saved-tournament selection.
- Added a process-wide installation reservation. Different installation directories may run concurrently; a second window attempting to run against an installation already in use receives a clear message. The reservation is released when the run goroutine exits and is safe to release more than once.
- Installation paths are normalized and symlinks are resolved when possible before checking reservations, reducing the chance of bypassing the guard by selecting the same installation through a different path.
- Updated README with the two tournament formats, bracket recovery, and multiple-window behavior.
- User verification: the user confirmed that round-robin and bracket execution work, bracket results are saved correctly, and bracket recovery works after closing and reopening the application. The user also identified a minor report issue: a completed bracket's HTML currently displays **In Progress**. This is acknowledged but intentionally deferred while concurrency support is completed.
- Latest implementation commits:
  - `9df5aa15b5fcf93e9b89b9c4f4e3bd0f5118cbef` — add per-installation tournament run coordination.
  - `f086d209d4ebcab398d948e4317273e3450104d2` — test per-installation tournament coordination.
  - `256b7753652f519311745bac20497a00602fa0b0` — enable independent tournament windows with per-installation execution locks.
  - `954aa6e43eac000fa41f07bf3e616d214ceabc5d` — normalize installation paths for execution coordination.
  - `48a663647291c240445c4bb380022e8f506170df` — document bracket tournaments and multiple installation windows.
- Automated tests and multi-window concurrency behavior still require user-side verification on Windows. The assistant environment cannot run the repository's Go build or GUI tests.


## 20. Parallel Ikemen GO processes within a tournament

- Clarified requirement: parallelism is multiple simultaneous Ikemen GO processes executing independent matchups belonging to one tournament, not multiple IkemenRanking windows.
- Added `ConcurrentMatches` to tournament run configuration. A value of 1 preserves the original sequential runner; higher values enable bounded batches (hard cap 64) of independent round-robin fights.
- Round-robin scheduling no longer materializes a second unbounded list of all pending fights. It builds one bounded worker batch at a time, waits for that batch, persists each successful result serially, and then schedules the next batch. Saved matchups are skipped when replay is disabled.
- Added a **Parallel matches** UI setting (1, 2, 3, 4, 6, 8, 12, 16). The selected worker count is stored in new tournament configuration and in bracket snapshots for resumption.
- Bracket runner executes independent matches concurrently within a round and does not begin the next round until the current round's matches are resolved. Each match's own result is passed to persistence; it no longer relies on a shared mutable result variable.
- Reinstated the per-installation tournament reservation: independent tournaments in separate IkemenRanking windows cannot write into the same installation's results at once, while one tournament can launch several Ikemen GO processes itself.
- Round-robin lifecycle metadata and UI progress are updated in batches; reports are generated once on completion instead of repeatedly scanning and exporting an ever-growing result set. Individual match results are still persisted immediately by the runner.
- Added concurrency tests for round-robin worker bounds and default sequential behavior.
- The previously acknowledged HTML bracket status label issue (completed tournament still showing **In Progress**) remains deferred, per the user's request.
- The user has not yet tested this parallel execution implementation. Go tests, Windows GUI behavior, actual multiple-process startup, and resource usage remain to be verified.


## 21. Progress reporting and concurrent match recovery

- Round-robin progress UI now receives a UI update after every successfully completed or skipped matchup, instead of every 50 matchups. In concurrent mode, the scheduler consumes worker results as they arrive, persists each successful result serially, and invokes the progress callback immediately; it no longer waits for the slowest process in the batch before showing earlier completions.
- Bracket execution likewise consumes and reports each completed match as it arrives within the current round. UI values are copied into local variables before scheduling Fyne callbacks to avoid reading mutable worker state later.
- The retry checkbox now also retries unreadable or malformed match-log results, in addition to unexpected process exits. Invalid settings, cancellation, and other non-retryable setup/storage errors are not retried. Intermediate failed logs are removed before the next attempt; the final failed log remains available for diagnosis.
- Match-log errors now include the underlying parser/read error as well as the preserved log path.
- Added a regression test for retrying a malformed match log and confirming its intermediate log is removed.
- User reported that multiple Ikemen GO instances launch correctly and produce correct match results. The user also reported that progress did not update during a run and that some instances displayed JSON-related confirmation/error dialogs. The progress issue is addressed in this change. The JSON dialogs are not yet diagnosed: the exact dialog text, engine log, Ikemen GO version/build, and whether the dialogs are engine-generated remain necessary to determine whether these are malformed match logs, engine configuration prompts, or shared-resource conflicts.
- Options requiring manual validation with parallel processes: retry behavior under actual process crashes and malformed logs; pause between batches; cancel while processes are active; resume after interruption; replay of completed matchups; random/fixed stage selection; speed and rounds configuration; bracket round transitions; and behavior at high worker counts. Pause remains safe-boundary behavior: active fights finish before pausing. Cancellation uses the shared context and should terminate active child processes.
- Automated tests and Windows GUI execution have not been run by the assistant. User should run `go test ./...` and perform targeted manual tests before considering this work complete.
