# agent-slack architecture

This note records the intended package layout so the code stays inside clean
boundaries. It mirrors the conventions of the sibling `agent-*` CLIs
(`agent-postmark`, `agent-stripe`, `lin`).

## Command layer (implemented)

`cmd/agent-slack` only calls `cli.Execute`. All CLI behavior lives in
`internal/cli`. Commands are registered by user-facing domain, one
`Register(parent)` per domain package or file:

- `root.go`: global flags (`--workspace`, `--format`, `--timeout`, `--debug`,
  `--full`), error formatting, command registration.
- `usage.go`: the LLM-optimized `usage` overview command, plus per-domain
  `<domain> usage` pages as command families land (see `cli-design.md`).
- `auth.go`: credential import, `list`, `test`. Delegates secret storage to
  `internal/credential`.
- `message.go`, `channel.go`, `user.go`, `search.go`, `workflow.go`,
  `canvas.go`, `unreads.go`, `later.go`, `file.go`, `api.go`: resource
  commands. Shared list/mutation factories and compact projections live
  alongside.

Destructive mutations (`message edit|delete`, `message action`, `scheduled cancel`,
`channel new|rename|invite`, `emoji add|remove`) return a structured `fixable_by: human`
error unless `--yes` is set; other writes are ungated. The full command tree, flag
defaults, projections, and the decisions behind them are in `cli-design.md`.

## Slack client (implemented)

`internal/slack` is the HTTP client layer with dependency injection:

- `Doer` interface and a sleep hook so 429 retry/backoff tests run without
  real network or delays.
- Two transports behind one `Client`: the browser path (`xoxc` token in the
  form body + `xoxd` cookie, direct `POST {workspace}/api/{method}`) and the
  standard token path (`xoxb`/`xoxp` Bearer against `https://slack.com`,
  overridable base URL). `APIMultipart` covers internal methods (`saved.*`)
  that ignore urlencoded params.
- 429s retry up to 3× honouring `Retry-After`, clamped to [1s, 60s] (60s
  covers Slack's strictest tier — 1 req/min on `conversations.history`/
  `.replies` for non-Marketplace apps). Each 429 fires the
  `WithRateLimitNotice` hook so the CLI emits a structured notice on stderr.
- Structured error mapping to `internal/errors.APIError` with `fixable_by`;
  `ErrorCode`/`IsAuthError` expose the Slack code without string matching,
  and `response_metadata.messages` details become hints.
- `WithAuthRefresh` is the auto-refresh seam: on an auth error the hook is
  consulted once per client for replacement credentials and the call retried.
  The CLI wires it to Slack Desktop re-extraction.
- Resolvers: `ResolveChannelID` (the `search.messages in:#name` one-call
  trick, pagination fallback), `ResolveChannelName`, `ResolveUserID`
  (ID/email/@handle), plus `EachPage` cursor pagination.
- `ResolveUsersByID`: per-workspace 24h disk cache of compact user profiles
  (the CLI cold-starts per agent call, so the cache must persist on disk).

The client does not know about profiles, config files, redaction, or output
formatting — those stay in `internal/cli` and `internal/output`.

## Credentials and auth import (implemented)

`internal/credential` and `internal/auth` are built.

`internal/credential` is the Store described under "Configuration and
credentials" below: creds.json metadata + macOS Keychain secrets behind a
`Keychain` interface (real `security` impl on darwin, no-op elsewhere, in-memory
for tests), with `__KEYCHAIN__` placeholders in the file. `--workspace`
selection (exact URL, else unique substring of url/host/name/team domain) lives
here as `Store.Resolve`.

`internal/auth` extracts credentials from local sources behind a **browser-
source registry** (`sources.go`): each importable browser is one entry mapping
to an extractor *family* that supplies only its config, so adding a browser is a
registry row, not a new command. The families:

- **gecko** (file-based; supports `--profile`): firefox, zen — `extractFromGecko`
  reads the profile's localStorage SQLite + `cookies.sqlite`, parametrized by a
  per-browser base dir (zen is a Firefox fork with the same layout).
- **chromium/AppleScript** (running tab; macOS): chrome, brave — read a
  logged-in Slack tab via `osascript`; brave additionally decrypts its Cookies
  DB.
- **chromium/file** (browser need not run): opera — `extractChromiumFromFiles`
  reads the Local Storage LevelDB + encrypted Cookies DB, the same core
  `ExtractFromSlackDesktop` uses.
- **webkit**: safari — tokens via Safari's AppleScript dialect (`do JavaScript …
  in <tab>`), the httpOnly `d` cookie via a `Cookies.binarycookies` parser
  (`binarycookies.go`); needs Develop-menu JS + Full Disk Access.

Pure, unit-tested cores reused across families: `parseLocalConfig` (Chromium
LevelDB value decode), `parseTeamsJSON`, `decryptChromiumCookie`
(PBKDF2-HMAC-SHA1 + AES-128-CBC), `parseBinaryCookies`, Firefox
`parseProfilesIni`, `ParseCurl`. Pure-Go deps (`goleveldb`,
`modernc.org/sqlite`) preserve the single static binary. The registry exposes
`ImportBrowser(name, profile)` / `SupportedBrowsers()`.

The `auth` CLI commands (`internal/cli/auth.go`) are import-only:
`import-desktop`, `import-browser <name>` (chrome/brave/firefox/zen/opera/safari,
completing names and marking which accept `--profile`), `parse-curl`, plus
`list`, `add`, `set-default`, `remove`. The store is
behind a `newStore` seam so CLI tests run against a temp file + in-memory
Keychain. Windows Slack Desktop / browser import works via DPAPI cookie
decryption (`dpapi_windows.go`). `auth add --form` prompts for secrets via a
native OS dialog so tokens never transit the agent's conversation.

## Rendering (implemented)

`internal/render` holds the pure conversion logic — no network, no I/O,
table-tested for behavior coverage:

- Slack permalink parsing (`/archives/<channel>/p<ts>` + `thread_ts`, with the
  truncated-URL heuristic) and CLI `<target>` parsing (`url.go`, `target.go`).
- Slack mrkdwn → Markdown, with :emoji: → unicode via a data table generated
  from the same emojilib dataset node-emoji uses (`mrkdwn.go`, `emoji.go`,
  `emoji_data.go`).
- Message → one Markdown string in priority order rich_text → Block Kit →
  legacy text+attachments, including forwarded-message handling
  (`message.go`, `richtext_mrkdwn.go`).
- Outbound: text → Block Kit blocks — `rich_text` (list/checklist/code/quote
  detection, inline parsing) plus standalone `header`/`divider`/`table` blocks
  (`blocks_outbound.go`, `structure_outbound.go`) — and mrkdwn
  escaping/mention promotion (`richtext.go`, `outbound.go`). Inline parsing uses lookarounds RE2 lacks, so the scanner is
  hand-written, and differentially fuzzed against a second implementation of
  the same grammar to shake out divergences.
- Raw message JSON → `MessageSummary` / `CompactMessage` shaping
  (`compact.go`). API-dependent pieces (user resolution, file downloads,
  snippet enrichment via `files.info`) stay in the client layer, which fills
  `DownloadedPaths` and `FileSnippet`.

## Configuration and credentials

- There is no separate config file: `credentials.json` at
  `~/.config/app.paulie.agent-slack/` (`$XDG_CONFIG_HOME`-aware — deliberately
  not `os.UserConfigDir`, which would scatter macOS state into
  `~/Library/Application Support`) holds the non-secret workspace metadata
  (URL, team id, default workspace) alongside `__KEYCHAIN__` placeholders,
  with a `version` field (currently 1). The directory deviates from the
  family's plain-tool-name convention because another Slack CLI already owns
  `~/.config/agent-slack/credentials.json` (same filename, different Keychain
  service); that file is read once to seed a missing store — metadata only,
  never written. The cache dir matches:
  `~/.cache/app.paulie.agent-slack` (`$XDG_CACHE_HOME`-aware, via
  lib-agent-cli's `xdg.CacheDir`), scoped per identity under
  `<team_id>/<user_id>/` which holds that identity's category caches,
  `downloads/`, and `emoji-images/` — cache rather than `XDG_DATA_HOME` or
  `XDG_RUNTIME_DIR`, because both are re-derivable and safe to purge (downloads
  re-fetch by immutable file ID; the user cache has a 24h TTL). See
  `cache-namespacing.md` for the identity model. All directories are created `0700` and files `0600`; temp
  snapshots (LevelDB/SQLite) use `os.MkdirTemp`. `AGENT_SLACK_CREDENTIALS`
  overrides the credentials path.
- `internal/credential`: tokens/cookies stored in the macOS Keychain under
  service `app.paulie.agent-slack` (matching `lin`'s `app.paulie.lin`), with
  per-alias accounts (`xoxc:<alias>`, `token:<alias>`, `xoxd:<alias>`). The
  credentials file (version 2) keys workspaces by a unique human alias; the
  workspace URL is metadata, so several aliases can hold credentials for the
  same Slack workspace (two humans, one team) — see
  `workspace-aliases.md`, including the one-shot v1 migration. On non-macOS,
  falls back to a file with restrictive permissions (`keychain_darwin.go` /
  `keychain_other.go` build-tag split, as in the siblings). CLI commands
  report token presence as booleans or storage names, never values.
- Concurrency: every read-modify-write of `credentials.json` and the settings
  `config.json` holds an exclusive advisory lock on a `<file>.lock` sidecar
  (`internal/fslock`), and writes replace the file atomically via
  temp-file-plus-rename. MCP fans tool calls out as parallel subprocesses of
  this binary, so two mutations (e.g. `SetIdentity` backfills) can race;
  without the lock the later save silently dropped the earlier one, and
  without atomic writes a lock-free reader could see a torn file — which
  `Load` treats as an empty store.

Credentials are **import-only** to start: there is no interactive setup dialog
(no `zenity` dependency). Tokens enter via `auth import-*` / `parse-curl` /
env vars and are written straight to the Keychain.

`auth import-desktop` reads Slack Desktop's Chromium *Local Storage* LevelDB to
recover `localConfig_v2`/`v3` (workspace `xoxc` tokens); the `xoxd` cookie comes
from Slack Desktop's separate cookie store. We read LevelDB with a pure-Go
reader (`github.com/syndtr/goleveldb/leveldb`) — no cgo, preserving the single
static binary — snapshotting to a temp dir first so a running Slack holding the
lock doesn't block us.

## Output

`internal/output`: format resolution (`json`/`yaml`/`jsonl`), pruning of null
fields, NDJSON list writer with `@pagination` meta lines, and the JSON error
contract.

## Mock server and tests (implemented)

`internal/mockslack` is a fixture-driven fake of the Web API (not a Slack
clone): per-method response queues with the last response sticky, recorded
calls for assertions, and an `ExpectToken` knob that answers `invalid_auth`
(without consuming a fixture) to exercise auth and refresh paths.
`cmd/mockslack` serves it standalone from a fixtures JSON file for manual
testing and CLI contract tests. Coverage combines: client unit tests
(headers, 429 retry, error mapping, refresh), render unit tests (the bulk of
behavior coverage), and CLI contract tests against
`mockslack`.

`EnableWebSocket` adds a fake event socket on `/websocket`: it upgrades the
connection, pushes a scripted frame sequence, answers pings, and records what
the client wrote. Queued HTTP responses cannot model a server that pushes on
its own schedule, which is what anything built on the event socket needs. The
default script (`DefaultEventScript`) covers the frame shapes a consumer must
survive — plain message, thread reply, edit, delete, reaction, typing,
presence, DM — with **fabricated** ids and text throughout. Captured workspace
traffic must never be copied into the fixtures. `cmd/mockslack -websocket`
serves the same script with spacing and a socket that stays open.

`agent-slack debug ws-capture` is the development counterpart: it opens the
real event socket with stored browser credentials and dumps every frame as
NDJSON. It is hidden from help, the usage card, and the MCP surface — a
learning tool, not part of the CLI contract.
