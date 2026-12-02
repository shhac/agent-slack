# CLI design: command surface, output, and LLM-first decisions

agent-slack's command surface, output contract, and LLM-first decisions,
following `lin` (the family's best-practice reference for result formats,
error hints, and lazy data pulls) for conventions.

## Principles

1. **LLM-only.** No interactive prompts, no browser opening, no editors, no
   CI-mode special cases. If a feature exists for a human at a keyboard, it is
   out of scope (not deferred).
2. **Token economy.** Compact projections by default; bulky payloads behind
   `--full`; truncation with explicit markers; `--counts-only` where
   applicable.
3. **Chainability.** Every output carries the IDs the next command needs
   (channel_id + ts everywhere; permalink where it's free to compute).
4. **Structured errors always.** JSON on stderr with `fixable_by` and a hint
   that names the exact follow-up command. Never a bare message.
5. **Stable, well-defined behavior where agents see it** (targets, rendering,
   search syntax); idiomatic Go where they don't (package layout, typed
   mappers, cobra registration).

## Command tree

`--workspace/-w`, `--format/-f`, `--timeout/-t`, `--debug/-d`, `--full` are
global persistent flags.

| Command | Key flags | Gate | Notes |
|---|---|---|---|
| `auth list` (alias `ls`, `whoami`) | | | implemented |
| `auth test` | | | calls `auth.test`; lands with read commands |
| `auth add / set-default / remove / import-* / parse-curl` | | | implemented |
| `message get <target>` | `--ts`, `--thread-ts`, `--max-body-chars` (8000), `--include-reactions`, `--resolve none\|cached\|auto\|fresh`, `--no-download` | | thread summary included; files auto-downloaded |
| `message list <target>` | `--thread-ts`, `--ts`, `--limit` (25, max 200), `--oldest`, `--latest`, `--with-reaction`, `--without-reaction`, `--max-body-chars` (8000), `--download`, reaction/user flags as get | | NDJSON; reaction filters require `--oldest`; DM auto-opens for `U…`/`@handle` targets |
| `message send <target> [text]` | `--thread-ts`, `--reply-broadcast`, `--attach` (repeatable; multiple files post together as ONE message with one comment — `blocks` when the text needs them, else `initial_comment` — not one message per file), `--blocks` (path or `-`), `--forward <permalink>`, `--schedule`, `--schedule-in` | | DM auto-opens for `U…` targets |
| `message edit <target> [text]` | `--ts`, `--slack-markdown`, `--attach` (repeatable), `--remove-attachment <F…>` (repeatable) | `--yes` | text optional when only changing attachments |
| `message delete <target>` | `--ts` | `--yes` | |
| `message action <target> [label]` | `--ts`, `--action-id`, `--block-id`, `--value`, `--field` (repeatable), `--wait` (5s) | `--yes` | presses an app message's button, or chooses in its menu/picker, via `blocks.actions`; `--field` fills the form the press opens; browser-only; reports the app's response (see behavior-reference) |
| `message react add/remove <target> <emoji>` | `--ts` | | |
| `message scheduled list` | `--channel`, `--oldest`, `--latest`, `--limit`, `--cursor` | | NDJSON |
| `message scheduled cancel <id>` | `--channel` | `--yes` | destroys a pending send |
| `message draft create <target> [text]` | `--blocks`, `--slack-markdown`, `--forward <permalink>`, `--attach`, `--thread-ts` (or a permalink target) | | browser-only; many drafts per target — returns the new draft id; threaded when `--thread-ts`/permalink |
| `message draft list` | | | NDJSON; unscheduled drafts (`date_scheduled == 0`), each with `id` + `file_ids` |
| `message draft get/edit/delete/send <target\|id>` | `edit`: `--forward`, `--attach`; `send`: `--schedule`, `--schedule-in` | | address by draft id, or by target when it has exactly one (else error with the ids); `send` posts (files via `files.share`), or promotes to scheduled |
| `usergroup list` | `--include-disabled`, `--limit` (200, max 1000), `--cursor` | | NDJSON, compact projection. Full set fetched once (one `usergroups.list`, cached) then sliced client-side with the same opaque offset cursor as channel/user/emoji lists |
| `usergroup get <usergroup…>` | | | id `S…` or `@handle`; 1..N ids; NDJSON default (one record or `{"@unresolved":{id,reason,fixable_by}}` per input in order); item-level miss → exit 0; auth failure → stderr+exit 1 |
| `usergroup members <usergroup>` | `--resolve none\|cached\|auto\|fresh`, `--include-disabled` | | compact projection includes the group's default channels/groups (`prefs.channels`/`prefs.groups`), no "best channel" opinion |
| `emoji list` | `--full`, `--limit` (200, max 1000), `--cursor` | | NDJSON sorted by name; **custom** emoji only. Lean by default (`name` + `alias_for`); `--full` adds image `url`. Paginated with the same opaque offset cursor as search (a busy workspace can have thousands) |
| `emoji get <name…>` | | | `:colons:` optional; 1..N names; NDJSON default (one record or `{"@unresolved":{id,reason,fixable_by}}` per input in order); item-level miss → exit 0; unified lookup over custom then standard (emojilib) sets; aliases followed one hop; exact name match (case-folded only, `-_+` not collapsed) |
| `emoji search <query>` | `--limit` (20, max 100), `--cursor`, `--full` | | fuzzy-ranks **custom** emoji over an in-memory set; rows carry `match` tier + `score`; query folded (case + `-_+`); opaque offset cursor in `@pagination` (mirrors Slack-cursor lists) |
| `emoji add <name>` | `--image <path>` or `--alias-for <name>` | `--yes` | creates a workspace custom emoji from an image upload (multipart `emoji.add` mode=data) or as an alias (mode=alias); needs a user/browser token; drops the `emoji` cache |
| `emoji remove <name>` | | `--yes` | deletes a custom emoji (multipart `emoji.remove`); drops the `emoji` cache |
| `cache info` | | | reports cached categories/entries per workspace |
| `cache warm` | `--page-delay` (1s), `--no-bots`, `--stale-only` | | paginates users/channels/usergroups/emoji (bots included by default for a complete set; `--no-bots` opts out; `--stale-only` re-warms only categories whose sentinel lapsed), paced for rate limits, streams JSONL progress |
| `cache purge` | `--workspace`, `--all-workspaces`, `--downloads` | | clears cached data |
| `config get/set/list/unset` | | | persists settings (e.g. TTLs) in `config.json` |
| `channel list` | `--user`, `--all`, `--limit` (100), `--cursor` | | NDJSON, compact projection |
| `channel new` | `--name`, `--private` | `--yes` | |
| `channel rename <channel>` | `--name` | `--yes` | `conversations.rename`; also sets a group DM's custom name; drops the `channel-info` cache and the old name's `channel-names` entry |
| `channel invite` | `--channel`, `--users`, `--external`, `--allow-external-user-invites` | `--yes` | |
| `channel mark <target>` | `--ts` | | mark-read; personal state |
| `user list` | `--limit` (200), `--cursor`, `--include-bots` | | NDJSON, compact projection |
| `user get <user…>` | | | 1..N ids (U…, @handle, or email); NDJSON default (one record or `{"@unresolved":{id,reason,fixable_by}}` per input in order); item-level miss → exit 0; auth failure → stderr+exit 1 |
| `user dm-open <users…>` | | | returns DM/group-DM channel id |
| `search all/messages/files <query>` | `--channel` (repeatable), `--user`, `--after`, `--before`, `--content-type`, `--limit` (20), `--max-content-chars` (4000), user-resolve flags | | NDJSON |
| `workflow list <channel>` | | | |
| `workflow preview <Ft…>` / `get <Ft…|Wf…>` | | | |
| `workflow run <Ft…>` | `--channel`, `--field Title=value` (repeatable) | | form submission needs browser auth + RTM WebSocket |
| `canvas get <canvas>` | `--max-chars` (20000) | | HTML→Markdown; dep chosen in this slice |
| `unreads` | `--counts-only`, `--max-messages` (10), `--max-body-chars` (4000), `--include-system` | | |
| `later list` | `--state`, `--limit` (20), `--max-body-chars` (4000), `--counts-only` | | NDJSON |
| `later save/complete/archive/reopen/remove` | `--ts` | | personal state, ungated |
| `later remind <target>` | `--in`, `--ts` | | duration parsing (30m, 2d, tomorrow…) |
| `file download <file-id>` | `--workspace` | | point pull to cache dir |
| `api call <method>` | `--params <json|->` | | raw escape hatch |
| `usage`, `<domain> usage` | | | see "usage system" |

## Mutation gating (`--yes`)

**Decision: gate destructive operations only.** Plain sends and reactions are
the tool's purpose and run ungated (like `lin`, which gates nothing). Gated:

- `message edit`, `message delete` — rewrite/remove existing content
- `message scheduled cancel` — destroys a pending send
- `channel new`, `channel invite` — create org-visible structure / change
  membership (external invites especially)
- `channel rename` — changes the name every member sees and posts a rename
  line in the conversation; covers a group DM's custom name too
- `emoji add`, `emoji remove` — create/delete a workspace-wide custom emoji
  (org-visible structure, like `channel new`)
- `message action` — presses a button on an app's message. Unlike `workflow
  run`, where the caller names a workflow it chose to run, a button's effect
  is whatever the app wired to it (accept an incident status change, approve
  a deploy) and cannot be read off the message. Its `confirm` dialog, which a
  programmatic press skips, travels in the preview instead.

Ungated by decision: `message send`, `react add/remove`, `workflow run`,
`later *`, `channel mark`, `user dm-open`, `api call`.

Gated commands normally refuse before any network call. `message action`
reads first (the message, to find the element) because the preview must name
the button and carry its confirm text; its local auth check also runs before
the gate, so nobody is asked to confirm a press a bot token could never make.

Without `--yes`, a gated command returns `fixable_by: human` describing
exactly what would happen and a hint with the rerun command including `--yes`.

This supersedes the broader "all writes gated" wording in
`initial-design.md`/`AGENTS.md` (updated to match).

## Output contract

- **Lists → NDJSON** (one object per line), trailing
  `{"@pagination":{"has_more":true,"next_cursor":"…"}}` when more exist.
  Follows the family convention.
- **Single resources → pretty JSON.** `--format json|yaml|jsonl` overrides.
- **Compact projections by default; `--full` returns the raw API payload.**
  Raw `users.list` profile blobs are huge; compact projections are the
  biggest token win.
  - channel: `id, name, is_private, is_im, is_mpim, is_archived, is_member,
    member_count, topic`
  - user: `id, name, real_name, display_name, is_bot, deleted, tz, email`
  - message: `render.CompactMessage`. `message get --full` adds the API
    message as a sibling `raw` instead of replacing the compact one (as
    channel/user do): `content`, the permalink, and the thread summary are
    built from it and would otherwise be lost. Lists stay compact.
  - search results / scheduled / later items: same compaction approach,
    fields fixed when each command is built
- **Truncation:** `--max-body-chars` defaults (8000 message
  get/list; 4000 search/later/unreads; 20000 canvas; `-1` unlimited),
  truncated content ends with `\n…`.
- **Lazy pulls stay opt-in:** `--include-reactions`, `--download` (below).
  Referenced-entity `--resolve` is the deliberate exception: it is **on by
  default for reads** (`auto` — cache, fetch misses, hint to warm) because a bare
  `<@U…>`/`<#C…>`/`<!subteam^S…>` is degraded content, not extra data; the
  completeness sentinel keeps a warm cache's resolution free. `members` lists
  keep `--resolve none` default (bulk profile expansion stays opt-in). Thread
  summary on `message get` stays — one cheap call, high value.
- **Permalinks:** `message get` and `message send` outputs include
  `permalink` (computed locally via `render.BuildMessageURL`, no API call).
  List rows omit it to keep NDJSON lean; `channel_id` + `ts` chain into
  `message get`.
- All confirmations are JSON.
- **`--format transcript`:** the one non-JSON success output — an opt-in
  human-readable rendering. Plain text on stdout; errors stay structured JSON on
  stderr. It always resolves speakers/mentions/reactors to names (a transcript is
  for a human, so `--resolve` is overridden). One token, two render families:
  - **Conversation** (`message get`/`list`) — chronological speaker turns, in
    `internal/render/transcript.go`. `message get` also closes with a dim
    `└ thread: N replies · <permalink>` footer.
  - **Grouped digest** (`unreads`, `later list`, `message draft list`/`get`,
    `channel list`/`get`, `user list`/`get`, `usergroup list`/`get`) —
    `internal/render/grouped.go`: a `──── summary ────` divider, then either
    message sections (channels for `unreads`, states for `later`) of
    `[time] <name|id>` items, or an entity listing of `Emphasize`d headlines with
    dim badges (members, `🔒 private`, `🗄 archived`, `✓ member`, `🤖 bot`, `DM
    open`). The `<foo> get` siblings reuse their `list` renderer over one item; a
    multi-target get appends a dim "Unresolved" section for misses.
  - **Document** (`canvas get`) — the canvas Markdown body verbatim under a dim
    `──── <title> ────` divider; the third render family, neither conversation
    nor digest.
  - Conversation-specific rendering decisions follow:
  - A `──── <date> (<zone>) ────` divider opens each day; headers then carry the
    **time only** (`[HH:MM:SS]`), since the date lives on the divider. `--tz`
    sets the zone (default `Local`, honors `$TZ`); `--with-ids` appends `⟨ts …⟩`.
  - **Speaker grouping:** consecutive messages from the same author, same depth,
    same day, within 5 min collapse under one header (no repeated `<name|id>`,
    no blank gap) — mirrors Slack's own UI.
  - **Thread tree:** replies render under their root with `├─`/`└─` connectors
    and aligned continuation, instead of bare indentation.
  - **Entity mentions resolve INLINE, reusing the JSON resolver + controls.**
    Where the JSON path expands `<@U…>`/`<#C…>`/`<!subteam^S…>` into
    `referenced_*` sidecar maps (an LLM dereferences them), the transcript
    rewrites the tokens in place to `@name`/`#channel`/`@group` — a human can't
    cross-reference a map. Both run the *same* machinery: `CollectReferencedIDs`
    → `ResolveReferenced` under the `--resolve` policy (none|cached|auto|fresh,
    default auto) with the same `cache warm` hint; only the application differs
    (in-place rewrite vs. sidecar). The rewrite is a pure render-layer pass
    (`render.ResolveMentionsForDisplay`, the read-direction analog of the
    outbound `slack.ResolveMentions`): it also turns `slack://` user/channel
    deep-links into their label and `<!date^…>` into its formatted fallback,
    masking code spans so a token in code stays literal. The digests
    (unreads/later/drafts) keep no raw blocks, so they collect ids from the
    already-rendered content (`render.CollectDisplayIDs`) and gained their own
    `--resolve` flag (transcript-only, like `--tz`/`--with-ids`). `--resolve
    none` leaves ids bare even in transcript — controls are uniform, not
    special-cased "always on".
  - **Color is environment-gated, never default-on.** `--color auto` (default)
    emits ANSI (dim metadata/timestamps/tree glyphs, bold-cyan speaker names)
    only when stdout is a TTY, honoring `NO_COLOR` and `CLICOLOR_FORCE`;
    `always`/`never` override. The piped/LLM path is not a TTY, so it stays
    plain — color helps a human at a terminal without ever polluting an agent's
    context. The render layer just honors `TranscriptOptions.Color`; the CLI
    decides it from the output target. The same `--color` gate also styles the
    **native wire formats** — JSON, NDJSON, and YAML — via `lib-agent-output`'s
    encoding funnel (structure dim, values prominent), not just the transcript
    renderer. The invariant holds across all of them: strip the escapes and the
    bytes are identical to the plain form, so the piped/LLM path is untouched.
    The one rule this imposes on the CLI: every stdout path must route through
    that funnel. `output.Print` (single resources, json/yaml list envelopes) and
    `output.NDJSONWriter` (the default NDJSON list/stream path) both do; the
    latter delegates to the shared writer rather than hand-rolling a
    `json.Encoder`, which is what once left NDJSON lists — the default list
    output — uncolored while every other surface colorized.
  - **Inline custom-emoji images are opt-in, off by default, and stream-gated.**
    `--images <off|auto|on>` draws workspace custom emoji (`:partyparrot:`) as
    real images inside the transcript via the Kitty graphics protocol, rather
    than leaving the shortcode as text. The mode mirrors `--color`: `off`
    (default) never draws; `auto` draws when stdout is a TTY **and**
    `graphics.Detect()` reports a Kitty-capable terminal (Ghostty/kitty/WezTerm);
    `on` forces past both checks (the escape hatch for a capable terminal the
    env heuristic doesn't recognize, like `--color always`). The single
    per-stream decision is `graphics.Active(stdout, mode)`; image emission
    additionally only happens on the transcript path, so the machine/LLM path is
    never touched. The flag is **bound opt-in** — not every family tool renders
    images, so it rides `libcli.Options{Images: true}` (the same opt-in pattern
    as `--expose`/`Options.Redacts`) and is hidden from `--help` and the MCP tool
    surface. Layering:
    the generic encoder + capability detection live in `lib-agent-cli/graphics`
    (the human-terminal runtime layer, beside `dialog` — *not* the zero-dep
    `lib-agent-output` wire contract, whose color invariant "strip escapes →
    original bytes" an image escape has no plaintext to satisfy). The render
    layer exposes one injected seam, `TranscriptOptions.InlineEmoji
    func(name) string` (nil on every non-image path), applied **last** — after
    link/mention rewriting and `--max-body-chars` truncation — so an escape is
    never split. The Slack-specific glue (resolve `:name:`→URL with one alias
    hop, fetch bytes, decode GIF-first-frame/PNG to PNG since Kitty decodes PNG
    only, dedup transmit-then-place) lives in `internal/cli/emojiimage.go` +
    `internal/slack/emojiimage.go`, keeping `graphics` Slack-agnostic and
    PNG-in.
  - **OSC 8 hyperlinks are the same shape as images.** `--hyperlinks
    <off|auto|on>` renders a `[label](url)` link's label as a clickable OSC 8
    terminal hyperlink instead of the plain `label (url)` form. The generic
    encoder + Mode/Active live in `lib-agent-cli/hyperlink` (sibling of
    `graphics`), bound opt-in via `libcli.Options{Hyperlinks: true}`, hidden from
    `--help`/MCP. It differs from images in one respect: OSC 8 has no reliable
    capability probe, so `auto` gates on a TTY alone — the sequence degrades to
    plain label text where unsupported. The render seam is
    `TranscriptOptions.Hyperlink func(url, label) string` (nil → plain form);
    `ApplyHyperlinks` rewrites the markdown links, applied in both the
    conversation and digest body pipelines. `internal/cli/hyperlink.go`
    additionally underlines and colors the label (ANSI SGR `4;36`) inside the
    OSC 8 wrap, so a link reads as a link even on terminals that don't tint OSC 8
    themselves.

## Message formatting dialect

**Decision: standard Markdown is the default dialect both ways; `--slack-markdown`
opts into Slack mrkdwn, independently per direction.**

- **Outbound** (`message send`/`edit`, `draft create`/`edit`): text is parsed as
  standard Markdown (`**bold**`, `*italic*`/`_italic_`, `~~strike~~`, `` `code` ``,
  `[label](url)`, lists, `>` quotes, ``` fences``), plus the extension
  `__underline__` (Slack rich_text supports `style.underline` but has no mrkdwn
  for it). `\` escapes a literal marker. The parser nests (inner runs inherit the
  outer style) and keeps single `~`, intraword `_`, and unclosed runs literal so a
  stray delimiter never cascades. Markdown formatting is emitted as **rich_text
  blocks** (the mrkdwn `text` field would show literal `**`), and the `text`
  notification fallback is the marker-stripped plain text. Pure plain text and
  mention-only text still send block-free.
- **Inbound** (`message get`/`list`, `search`, `unreads`, `later`): the rich_text
  → mrkdwn intermediate is converted to standard Markdown in one pass
  (`MrkdwnToMarkdown`): emphasis `*x*`→`**x**`, `~x~`→`~~x~~`, links/mentions/emoji
  already normalized; code/fence/angle spans are masked so their delimiters are
  preserved.
- **Nested lists (decision): depth and numbering round-trip in both directions.**
  A list is emitted as one `rich_text_list` block per (depth, style) run, so one
  source list becomes several sibling blocks. Depth is resolved with a ladder of
  the indent widths already opened — 2-space, 4-space and tab sources all nest,
  and an outdent to a width nobody opened lands on the nearest enclosing level
  rather than inventing one. Ordered runs carry a per-depth running count as
  `offset`, so a sub-list doesn't restart the numbering above it; returning to a
  shallower depth discards the deeper counts, so the next sub-list starts at 1.
  A blank line between items is a loose-list separator, not a list terminator —
  only a non-list, non-blank line ends the list and resets numbering. Depth is
  capped (`maxListIndent`) when resolved rather than when emitted, so anything
  past the cap collapses into one run; capping at emit time instead would leave
  sibling runs sharing an indent, which reads as un-nested. The inbound renderer
  honours `indent`/`offset` symmetrically, keeps empty items in place (dropping
  one silently renumbers everything below it), and joins consecutive list blocks
  with a single newline (a blank line would split one logical list back into
  several), so send → read-back reproduces the source text.
- **Standalone structures (decision): headings, dividers and tables are their
  own blocks; checklists ride on lists.** Slack's composer writes a heading as a
  `header` block with `level` 1–3 and a rule as a `divider` block, so `#`–`###`
  and `---` map to exactly those (deeper `####` clamps to 3 — Slack rejects
  other levels). GFM pipe tables become a `table` block, which the composer
  can't produce but user tokens can post. `- [ ]`/`- [x]` set `checklist` on the
  list run and `checked` on each item; ordered checklists stay ordered so a box
  mid-list doesn't break the numbering. Prose between these blocks is flushed
  into its own `rich_text` block, preserving order. A heading that a plain-text
  header can't hold (a link, a mention, over 150 chars) becomes a bold line
  rather than dropping the link — Slack's own `markdown` block conversion
  instead mangles a mention into literal text. Setext headings aren't
  supported: `---` under a paragraph is a divider. Structure is recognised in
  both dialects (like lists): it's line-level, and the mrkdwn text field can't
  draw any of it. `\#`, `\-` and `\|` escape it. The 50-blocks-per-message
  limit is not pre-checked; Slack's `invalid_blocks` error names the field and
  is already agent-fixable. Inbound, headers render as ATX headings (a
  level-less app header as `#`), dividers as `---` only between content (so a
  dividers-only message still falls back to `text`), tables as pipe tables with
  alignment, and checklist items with their box — so send → read-back
  reproduces the source.
- **Images (decision): `![alt](src)` on its own line is an `image` block.**
  `src` is classified by shape — `http(s)://` → `image_url` (Slack fetches it),
  `F…` → `slack_file.id`, anything else → a local path. Rendering stays free of
  I/O: it records the path on the block (`json:"-"`), and the CLI uploads every
  local image unshared (`completeUploadExternal` with no channel), waits until
  Slack has processed it, then sets `slack_file.id` — on send, edit, draft and
  forward-caption paths alike. Posting the block shares the file into that
  conversation. A path in message text is a quieter channel than `--attach`,
  so only content that sniffs as `image/*` is uploaded; anything else is an
  agent-fixable error before a byte leaves. Repeated paths upload once. An
  image mid-sentence stays text (Slack has no inline image element). Inbound,
  an image renders as `![alt](F… "title")`, preferring the file id over the
  auth-only files-pri URL, so a read image re-sends unchanged.
- **`--slack-markdown`** is a per-command flag (each invocation is one direction,
  so per-command flags give independent in/out control). Outbound: interpret text
  as Slack mrkdwn (current single-delimiter scanner). Inbound: return the native
  Slack mrkdwn intermediate unchanged. **Mention resolution always runs** — the
  flag only governs the formatting dialect. `--blocks` and the `api` command
  bypass conversion entirely.

**Mention resolution (decision): `@name`/`@group` resolve at send time.** Before
the text is formatted, `ResolveMentions` rewrites bare `@handle`/`@group` tokens to
`<@U…>` / `<!subteam^S…>` so both the blocks and the `text` field carry real
mentions. Users resolve via the existing handle cache; usergroups via a new
`usergroups` cache (handle→`S…`, 24h, warmed in one `usergroups.list` call). IDs
(`@U…`) and broadcasts (`@here`) are left for the outbound formatter; a bare name
is tried as a user first then a usergroup; unresolved handles stay literal. The
resolver needs a client, so the CLI resolves the target client *before* building
the (pure) request.

Bare `#channel-name` tokens also resolve outbound to `<#C…>` channel links:
cache-first (`channel-names`), then one `search.messages` lookup; unresolved
names stay literal, and already-formed `<#…>` tokens and code spans are left
untouched. A channel ref is distinguished from a Markdown heading structurally —
`#name` is flush against the `#` (a channel) whereas `# ` with a trailing space
is a heading — and all-digit refs like `#5` are ignored.

**Inline link chips (decision): an unlabeled link is upgraded to the chip Slack's
own composer produces.** A human pasting a URL into Slack gets an inline "chip"
(an icon + a scheme-stripped pill), not a raw-URL link or a below-card unfurl. To
match that, `UpgradeOutboundLinks` rewrites the outbound rich_text after rendering:

- A **same-workspace message permalink** → a `message_mention` element carrying
  `channel_id`/`message_ts`/`thread_ts`/`url` (all derived from the permalink, no
  API call). Recognised in any unlabeled form *and* bare in running text.
- Any **other unlabeled web URL** → a `link` element whose `text` is the
  scheme-/trailing-slash-stripped URL with `truncated: true` — byte-identical to
  the composer's output, so Slack renders the chip. Only the explicit unlabeled
  forms `[url](url)` and `<url>` qualify; a truly bare URL in text is left alone,
  honoring the "bare URLs don't auto-link" contract. `message_mention` wins over a
  plain link chip; without workspace context the permalink degrades to a link chip.

A **deliberately labeled** link (`[label](url)` / `<url|label>`, label ≠ url) is
always preserved — the chip can't carry a label. The upgrade runs in the shared
`outboundTextAndBlocks`, so send/edit/forward/draft all get it; when a chip is the
only thing forcing blocks, blocks are force-built so it can be carried.

## Drafts and scheduled messages

**Decision: drafts and scheduled messages are the same `drafts.*` store (browser
auth), all addressed by id.** See `behavior-reference.md` for the API model
(the `is_from_composer` slot semantics, no `drafts.send`, `client_last_updated_ts`).

- **Hand-off drafts → `is_from_composer: true`, id-addressed** (many per target).
  We deliberately use the composer slot: it never pre-fills the user's input box
  (no accidental send) and isn't capped at one per target, so concurrent agents
  don't collide. `message draft` is a command group:
  - `create <target> [text] [--blocks] [--attach]` — the LLM→human hand-off ("I've
    written it; review and send"). Never conflicts; returns the new draft id.
  - `list` — unscheduled drafts (`date_scheduled == 0`, not deleted/sent):
    `{id, channel_id, text, file_ids}`. Includes drafts the user started in-app —
    they're indistinguishable from ours (no source field).
  - `get|edit|delete|send <target|id>` — address by draft id, or by a target when
    it holds **exactly one** draft; a target with several errors and lists the
    candidate ids rather than guessing (which could send a draft the user was
    typing). `send` posts now — `files.share` when the draft carries files, else
    `chat.postMessage` with `draft_id` (Slack clears the draft atomically, no
    separate delete); `send --schedule/--schedule-in` instead **promotes** it to a
    scheduled message in place (one `drafts.update` with `date_scheduled`, same id,
    re-sending `file_ids` — it then lives under `scheduled`). Missing draft →
    `fixable_by: agent` hint to `create`. `delete`/`edit` filter to unscheduled
    drafts, so scheduled messages are managed only via `scheduled`.
- **Scheduled messages → id-addressed** (many per target). `scheduled list` /
  `scheduled cancel <id>` (browser cancel needs no `--channel`; bot/user tokens
  do). Bot/user tokens use `chat.scheduleMessage` / `chat.scheduledMessages.list`
  / `chat.deleteScheduledMessage` unchanged; the draft group is browser-only
  (drafts are a client feature → `fixable_by: human` on a bot/user token).
- **Liveness over caching, but write-warm for completion (decision):**
  `draft`/`scheduled` `list`/`get` always hit the API fresh and never *read* a
  cache — this is the instant-messaging edge where a stale read is wrong. But
  `scheduled list` and `draft list` each *write* the ids they just fetched into a
  `scheduled` / `drafts` cache category (write-only warm), so `scheduled cancel
  <id>` and `draft get|edit|delete|send <id>` can offer id completions. The split
  is what keeps liveness intact: the command path is always live; only the
  completion path (a pure cache-file read, no API/creds) consumes the warmed ids.
  Neither category is part of `cache warm` (that sweeps stable resolution data —
  users/channels/usergroups); stale ids (a sent, deleted, or promoted draft) are
  not actively evicted but age out at the category TTL — a completion offering a
  gone id just errors gracefully when used.
- **Forwarding (`--forward <permalink>`) (decision):** `message send
  --forward <permalink>` forwards a message. Browser (xoxc) auth uses
  `chat.shareMessage` to post a real `is_share` card; other token kinds fall
  back to a permalink unfurl. Same-workspace only. Drafts embed the permalink
  form (no share card at draft time); `draft create`/`edit` take `--forward`
  the same way.

## File downloads

**Decision: `message get` downloads automatically; everything else is
metadata-only unless asked.**

- `message get`: auto-download to the cache dir (XDG
  `~/.cache/app.paulie.agent-slack/downloads`), `--no-download` to skip. You
  usually fetched one message to read its attachment.
- `message list` / `search` / `unreads`: emit file metadata only
  (`id, name, mimetype, mode, permalink`); `--download` opts in.
- `file download <file-id>`: point pull for a file seen in any listing
  (lin's lazy-pull pattern). Canvas-mode files convert to Markdown.
- Failed downloads surface an `error` field on the file entry, never abort
  the command.

**Reading downloads over MCP (`agent-slack mcp`).** An MCP client has no
filesystem, so a `files[].path` is useless to it. The MCP server (from
`lib-agent-mcp`) is opted into a read-only file tool over the cache dir:
`WithFileRoots(xdg.Root("cache", appCacheDir()))` in `internal/cli/root.go`.
Two things follow, with **no extra CLI code**:

- The bridge rewrites any absolute `path` under the cache root in tool output
  into a host-free reference `{"@type":"file","root":"cache","path":"downloads/F…"}`.
- A native `fs` tool (`find`/`ls`/`get`) lists and reads those files relative to
  the root; `get` returns images as MCP image blocks, text verbatim, other
  binary as an embedded resource, refusing files over a small inline limit.

Plain-CLI behavior is unchanged — `path` stays a real host path the agent Reads
directly. The host path is never exposed over MCP. With OAuth named
principals, the root is resolved per call: each principal's `fs` view (and
FileRef rewriting) is narrowed to their alias's `<team_id>/<user_id>` cache
subtree via `mcpFileRootScope` — fail-closed when unresolvable — so one
principal can never list another's downloads. Design: lib-agent-mcp
`design-docs/file-access.md` and `design-docs/multi-user.md`.

## Resolution cache

**Decision: persist repeated resolutions per workspace; never message bodies.**
The CLI cold-starts each invocation, so resolutions are re-paid every run.

- **Storage: JSON files**, one per identity per category, under a
  per-identity subdir `<cacheDir>/<team_id>/<user_id>/<category>.json`. Chosen
  over SQLite: these are tiny key→value maps, JSON has no cross-process lock
  contention (agents fan out), needs no schema/migration, and stays
  human-debuggable. (`modernc.org/sqlite` stays in the binary for cookie DBs
  only.) The subdir groups an identity's caches (and its downloads + emoji
  images) and makes per-identity purge one rmdir. The cache is scoped by
  `(team_id, user_id)` rather than workspace host so a re-auth as a different
  user can't read the previous user's per-user data — see
  **[cache-namespacing.md](cache-namespacing.md)** for the identity model,
  lazy `auth.test` resolution, and on-disk layout.
- **Categories + default TTL**: `users` ID→profile, `usergroups` handle→`S…`,
  `emoji` name→custom-emoji, `dm-channels` user-id-set→DM/group-DM channel id
  (24h each); `handles` @handle/email→ID,
  `channel-names` name→ID, `channels` ID→meta, `workflow-list`
  channelID→annotated workflows, `workflow-triggers` Ft→preview,
  `workflow-schemas` Wf→schema, `scheduled` id→compact scheduled-message
  (write-only, completion-only) (1h each). Stable data lasts a day; volatile
  name/membership mappings an hour.
- **`dm-channels`** (decision): the permanent user→channel mapping
  `conversations.open` returns, so a later `message list @user`/`send @user`
  skips the round trip. Message history is never cached — only the channel id —
  so reads still surface new messages. Populated two side-effect-free ways:
  lazily on a real DM open, and at warm time from the **already-open DM list**
  (`conversations.list types=im`, which `warmUsers` already fetches for `dm_id`
  annotation — so a users warm fills it free, and `cache warm dm-channels` does
  it standalone). It must NEVER be warmed by `conversations.open` on users no DM
  exists with yet — that *creates* the DM. Warm reads the existing list only.
  Slack's own client boot works the same way: `client.userBoot` returns
  `ims[]` (`{id, user}`) for every open DM in one call and never opens one to
  enumerate.
- **Custom emoji** (decision): `emoji list`/`get` are backed by a single
  `emoji` category (name is the key — unlike `usergroups`, no separate id, so
  one store suffices, not the handle-index + entity-store pair). It holds the
  workspace's **custom** set only and *complements* the static emojilib unicode
  table in `internal/render` (which carries the ~1.8k standard emoji and is what
  `get` falls back to). `emoji.list` returns the whole set in one (paged) sweep,
  so a fetch arms the completeness sentinel and a later name miss is
  authoritative. **We cache name→URL/alias metadata, never the image bytes** —
  an agent consumes names and alias targets, not pixels, and bytes would violate
  the "no bulky payloads" rule. **Not sharded** (e.g. by name prefix): the cache
  is load-once-whole-file, `list` needs every entry anyway, and the per-file
  completeness sentinel doesn't survive splitting; even a 20k-emoji workspace is
  only a few MB. TTL is 24h (matching `users`): long enough to avoid re-fetching,
  short enough that a freshly-added emoji isn't reported missing for more than a
  day (there is no per-emoji lookup endpoint, so a `get` miss re-fetches the
  whole list). `emoji search` ranks this same in-memory set with a tiered
  scorer (exact → prefix → token-prefix → substring → bounded edit-distance
  fuzzy) and folds the query (case + `-_+` collapsed) so compound names match
  loosely — distinct from `get`'s exact match. Results paginate with an opaque
  offset cursor surfaced in the standard `@pagination` meta, mirroring how the
  Slack-cursor lists hand back a `next_cursor`.
- **`workflow list` validates + warms** (decision): the listing endpoints
  (`bookmarks.list`/`workflows.featured.list`) carry no liveness info, so a
  deleted-but-bookmarked trigger used to list fine and only fail on `preview`.
  `ListChannelWorkflows` now validates every listed trigger in ONE batched
  `workflows.triggers.preview` call — stale/inaccessible ones are flagged
  `stale`+`stale_reason` inline, and each live trigger's preview cache is
  warmed for free from the same response. Best-effort: if the batch call
  fails, the list returns unannotated rather than erroring. The whole
  annotated result is cached per channel, so a repeated `workflow list` is 0
  API calls instead of 2–3.
- **Generic batch cache** (`internal/slack/cache.go`): load-once/save-once
  snapshots with a per-T validator (the user batch resolver would otherwise
  regress into per-key file I/O + a write race). Best-effort throughout: a
  cache must never fail a command.
- **Wired via the Client** (`WithCache`, built once in `clientOptions`), so the
  many resolvers read `c.cache` + `c.currentAuth().WorkspaceURL` with no
  signature churn. Known blind spot: a standard-token env client without
  `SLACK_WORKSPACE_URL` has no host → caching no-ops (same as before).
- **Controls**: `--no-cache` (no read/write; `AGENT_SLACK_NO_CACHE`),
  `--refresh-cache` (skip reads, still write), `--cache-ttl` /
  `AGENT_SLACK_CACHE_TTL[_<CATEGORY>]` (0 disables reads). User resolution is a
  single tri-state `--resolve none|cached|auto|fresh` (replacing the old
  `--resolve-users`/`--refresh-users` pair, where refresh silently implied
  resolve); `fresh` is the per-command cache-bypass for user profiles, distinct
  from the global `--refresh-cache`.
- **Never cache**: message bodies, rejections (a transient `trigger_not_found`
  must not stick), or the side-effecting `workflow run` bookmark resolution.
- **Read-through on get/list, two freshness tiers** (decision): one stored
  `fetched_at`, two thresholds. Completions and name→ID resolution tolerate the
  long category TTLs (1h/24h); serving a `get`/`list` as fresh uses a short
  window (`get`/`list` TTLs, default 5m). `channel get` reads a dedicated
  `channel-info` cache (raw `conversations.info`, so it serves compact AND
  `--full`, and never the partial list-warmed entity record); `user get` serves
  from the users entity store (uniform). `channel list`/`user list` cache the
  page keyed by query (`conversations-pages`/`users-pages`) so a repeat within
  the window is free. Modes (`--no-cache`/`--refresh-cache`) apply throughout.
- **TTL precedence**: `--cache-ttl` flag > per-category env > global env >
  persisted `config set cache.ttl.<cat>` > built-in default.
- **`cache` and `config` are separate top-level commands** (decision): `cache
  info|purge` *operates on cached data*; `config get|set|list|unset` *persists
  settings* (the TTLs) in `config.json` beside `credentials.json`. Nesting purge
  under config read as "configure a purge," which it isn't. `gc` was rejected:
  entries are ignored past TTL and pruned on the next write, files are tiny, and
  `purge` covers a clean slate.

## Credentials: resolution and refresh

- Resolution order per invocation (unchanged): `--workspace` flag → env
  (`SLACK_TOKEN`, `SLACK_COOKIE_D`, `SLACK_WORKSPACE_URL`) → stored default.
- **No first-run auto-extraction.** There is no first-run auto-extraction:
  when nothing is configured we return `fixable_by: human` with hint
  `run 'agent-slack auth import-desktop'`.
- **Desktop auto-refresh kept** (decision): on `invalid_auth`/`token_expired`,
  re-extract from Slack Desktop **for already-configured workspaces only**,
  retry the command once, note the refresh on stderr. Skipped when
  credentials came from env vars. xoxc rotation is the #1
  failure mode; this makes it self-healing instead of human-fixable.
- **`auth add --form`** (decision): agents must never see or relay raw
  tokens. `--form` opens a native OS dialog (zenity) for whichever secret is
  missing; an `xoxc-` answer triggers a follow-up prompt for the `xoxd`
  cookie. The no-secret error hints agents toward `--form`.
- **Windows support** (decision): `import-desktop` and the file-based
  `import-browser` sources (firefox, zen, opera) work on Windows. Chromium
  cookie decryption uses the DPAPI scheme: AES-256-GCM key
  wrapped by `CryptUnprotectData` in the profile's `Local State`, `v10`
  values are `nonce(12)‖ciphertext‖tag(16)`. Only the DPAPI syscall is
  build-tagged (`dpapi_windows.go`); the GCM/Local State parsing is pure and
  unit-tested on every platform. DPAPI round-trip + end-to-end tests live in
  `dpapi_windows_test.go` and only run on Windows machines. App-bound
  ("APPB", Chrome 127+) keys are rejected with a parse-curl hint. Secrets
  fall back to the credentials file (no Windows Credential Manager yet).
- **Keep `modernc.org/sqlite`** (decision, ~4.2MB of the binary): it backs
  real functionality (cookie/localStorage DB reads incl. WAL sidecars) with
  zero runtime dependencies; shelling out to system `sqlite3` or a minimal
  reader was rejected (WAL handling risk on Firefox `cookies.sqlite`).

## `api call` escape hatch

`agent-slack api call <method> --params '<json>'` (or `--params -` for
stdin) posts to any Slack API method with stored credentials, printing the
raw response. **Decision: ungated** — it is an explicit power tool and the
caller typed the method name. The `usage` text says wrapped commands are
preferred. This is `lin api query` translated to Slack's method-call model.

## Errors and hints

`{error, fixable_by, hint?}` on stderr, exit code 1 (already scaffolded).
Conventions lifted from lin:

- Hints name the exact next command: `run 'agent-slack auth import-desktop'`,
  `pass --ts from 'message list' output`, `run 'agent-slack usage'`.
- Ambiguous `--workspace` errors enumerate the candidate workspaces.
- Unknown subcommands return a structured `fixable_by: agent` error listing
  the valid subcommands (lin's `HandleUnknownCommand`), not bare cobra help.
- Mapping: bad input → `agent`; auth/permissions/missing creds → `human`;
  429/5xx/network → `retry` (the client layer maps these).
- `possiblyTruncated` permalinks (thread_ts without cid) warn on stderr that
  the shell likely ate `&cid=…`.

## usage system

- `agent-slack usage`: ~1k-token overview — domains, target syntax, ID
  formats, pagination, truncation, error contract, gating, auth setup.
- `agent-slack <domain> usage` (message, channel, search, …): detailed
  per-domain docs with flags, defaults, and output field lists, written for
  an LLM reader (lin's per-domain usage pages are the model).
- Ship `skills/agent-slack/SKILL.md` in-repo, kept in sync with the surface.

## Out of scope (decisions)

- **No browser-based draft editor** / draft HTTP server / embedded HTML
  editor / browser launching (`open`/`xdg-open`) + its CI mode: LLM-first
  rules out browser-opening features entirely.
- **No self-update (`update`/`upgrade`) command**; distribution is
  brew/`go install`.
- **First-run browser auto-extraction** (see Credentials).
- Plain-text output paths, interactive terminal anything. (Native OS dialogs
  are the one sanctioned interaction: `auth add --form` prompts the human for
  a secret via zenity so tokens never transit the agent's conversation —
  superseding the earlier blanket "no zenity" call. Family precedent:
  agent-posthog.)

## Output & behavior choices (quick reference)

- **Lists:** NDJSON + `@pagination` trailer.
- **channel/user list:** compact projections, `--full` for raw.
- **Errors:** structured `APIError` JSON + hints.
- **`--workspace`:** global persistent flag.
- **Mutation gating:** `--yes` on edit/delete/scheduled-cancel/new/invite.
- **File downloads:** auto on get only; `--download`; `file download`.
- **First-run creds:** explicit `auth import-*` + hint.
- **Raw API access:** `api call` escape hatch.
- **Self-docs:** `usage` + per-domain usage + SKILL.md.

## Implementation order (all complete)

1. **Client + mockslack**: DI transport (browser + standard), 429
   retry/backoff, error mapping, auto-refresh hook, pagination helper,
   channel/user resolvers, per-run user cache.
2. **Read slice A**: `auth test`, `message get/list`, `channel list`,
   `user list/get` (+ compact mappers, usage pages as commands land).
3. **Read slice B**: `search *`, `unreads`, `later list`, `canvas get`
   (HTML→MD dep decided here), `file download`.
4. **Writes**: `message send/edit/delete/react/scheduled`, `channel
   new/invite/mark`, `user dm-open`, `later` mutations, `api call`.
5. **Workflows last**: `workflow list/preview/get/run`; `run --field` brings
   the RTM WebSocket dependency (`github.com/coder/websocket` — small,
   maintained, no transitive deps).

New dependencies taken: `github.com/coder/websocket` (workflow form
submission needs a short-lived RTM WebSocket; zero transitive deps) and
`github.com/JohannesKaufmann/html-to-markdown/v2` (canvas HTML→Markdown,
with GFM support).
