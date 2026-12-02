# agent-slack

Slack CLI for AI agents — a token-efficient, structured-output tool for reading
and (carefully) writing Slack from an LLM agent. It belongs to the `agent-*` CLI
family (`agent-postmark`, `agent-stripe`, `lin`, …), sharing their conventions,
output contract, and credential handling.

> **Status:** feature-complete. The full command surface is implemented and
> tested against a fixture Slack server (`internal/mockslack`). See
> [`design-docs/`](design-docs/) for design decisions.

## Why Go

A single static binary with no runtime dependency, fast startup (matters for
per-call agent invocation), and alignment with the rest of the `agent-*` CLI
family so conventions, output contract, and credential handling are shared.

## Features

- **LLM-shaped output**: NDJSON lists, JSON single resources, aggressive pruning
  of empty fields, body truncation via `--max-body-chars`.
- **Markdown both ways**: send and read standard Markdown — including
  headings, dividers, pipe tables, checklists and inline images (local files
  upload on send), sent as the Block Kit blocks Slack's own composer uses.
- **Structured errors**: every failure is JSON on stderr with `fixable_by`
  (`agent` | `human` | `retry`) and a `hint`.
- **Keychain-first credentials**: browser (`xoxc`/`xoxd`) and bot (`xoxb`/`xoxp`)
  tokens stored in the macOS Keychain; secrets never printed.
- **Mutation safety**: destructive commands (`message edit|delete`,
  `message action`, `scheduled cancel`, `channel new|rename|invite`, `emoji add|remove`) require `--yes`
  and describe what would happen without it.
- **Live delivery**: `message await` blocks until the next reply (or reaction)
  and `message stream` emits events as NDJSON — over the same WebSocket the
  Slack client uses, so neither polls or spends rate-limit budget. Browser auth
  streams; a bot token falls back to polling for `await`. `--conversation`
  holds a multi-turn exchange: replies in the thread or the channel, and
  reactions on your messages, all count.

- **Multi-workspace**: disambiguate with `--workspace <url-or-substring>`.
- **MCP server** (`agent-slack mcp`): exposes the command tree to MCP clients.
  With OAuth, named principals (`agent-slack mcp pair add <name> --bind
  workspace=<alias>`) each act as their own workspace alias, fail-closed.
  A principal minted *without* `--bind` self-enrolls in the browser during
  the OAuth approval: after entering their pairing code they paste their own
  Slack token (xoxc + d cookie, or xoxp/xoxb), it is verified via `auth.test`
  and stored under their name, and the binding is written automatically.
  Includes a read-only `fs` tool so a client with no filesystem can read back
  downloaded attachments — `fs get cache <team_id>/<user_id>/downloads/F….png`
  returns the bytes (images as image blocks). Downloaded `path`s in tool output
  are rewritten to host-free `{root,path}` references automatically; pass the
  reference's `path` verbatim.

## Installation

### Homebrew

```bash
brew install shhac/tap/agent-slack       # upgrade: brew upgrade shhac/tap/agent-slack
```

### Go install

```bash
go install github.com/shhac/agent-slack/cmd/agent-slack@latest
```

Installs a binary stamped `dev`; for a version-stamped build, clone and
`make build`. Prebuilt binaries are also on the
[releases page](https://github.com/shhac/agent-slack/releases).

### Build from source

```bash
git clone https://github.com/shhac/agent-slack.git
cd agent-slack
make build
```

### Claude Code / AI agent skill

```bash
npx skills add shhac/agent-skills --skill agent-slack --global
```

Installs the `agent-slack` skill globally so Claude Code (and other AI agents) can discover and use it automatically. It ships from [`shhac/agent-skills`](https://github.com/shhac/agent-skills) — the whole family's skills in one repo, so `npx skills update` checks a single source no matter how many you use. Want several at once? Run `npx skills add shhac/agent-skills --global` and pick from the list.

## Getting started

```bash
agent-slack auth import-desktop            # from Slack Desktop (macOS/Linux/Windows; App Store Slack on macOS 14+ needs Full Disk Access for your terminal)
agent-slack auth import-browser firefox    # or a browser: chrome|brave|firefox|zen|opera|safari
agent-slack auth test                      # verify credentials
agent-slack auth usage                     # every auth method (browser caveats, bot tokens, cURL, env vars)
agent-slack usage                          # LLM-oriented overview
agent-slack message usage                  # per-domain detail pages
```

## Command Surface

| Domain     | Commands |
|------------|----------|
| `auth`     | `list` (`ls`), `test`, `add`, `set-default`, `remove`, `import-desktop`, `import-browser <name>`, `parse-curl` |
| `message`  | `get`, `list`, `await`, `stream`, `send`, `draft`, `edit`*, `delete`*, `react add/remove`, `scheduled list/cancel`* |
| `channel`  | `list`, `get`, `members`, `new`*, `rename`*, `invite`*, `mark` |
| `user`     | `list`, `get`, `dm-open` |
| `usergroup`| `list`, `get`, `members` (subteams; surfaces each group's default channels) |
| `emoji`    | `list`, `get` (custom emoji; `get` falls back to standard unicode), `search` (fuzzy-ranked, paginated), `add`*, `remove`* |
| `search`   | `all`, `messages`, `files` |
| `workflow` | `list`, `preview`, `get`, `run` (incl. `--field` form submission) |
| `canvas`   | `get` |
| `unreads`  | (top-level) |
| `later`    | `list`, `save`, `complete`, `archive`, `reopen`, `remove`, `remind` |
| `file`     | `download` |
| `cache`    | `info`, `warm`, `purge` |
| `config`   | `get`, `set`, `list`, `unset` |
| `api`      | `call` (raw escape hatch) |

\* destructive — requires `--yes`, otherwise returns a description of what
would happen.

A fixture Slack server for manual testing ships as `cmd/mockslack`:

```bash
go run ./cmd/mockslack -addr 127.0.0.1:8765 -fixtures fixtures.json
agent-slack --base-url http://127.0.0.1:8765 auth test
```

`-websocket` additionally serves a fake event socket with fabricated message,
edit, reaction, and bookkeeping frames, so `message await`/`message stream` can
be exercised without a real workspace:

```bash
go run ./cmd/mockslack -addr 127.0.0.1:8765 -websocket
```

## Development

```bash
make test        # go test ./... -count=1
make vet
make lint        # golangci-lint
make dev ARGS="usage"
```

## License

PolyForm Perimeter License 1.0.0 — see [LICENSE](LICENSE).
