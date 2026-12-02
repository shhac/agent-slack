# Behavior reference: Slack API handling agent-slack relies on

The Slack-side behaviors, parsing rules, and algorithms the implementation
depends on. Keep this current as the handling evolves.

## Slack permalink / target parsing

- Format: `https://{workspace}/archives/{channel}/p{ts_no_decimal}[?thread_ts=…]`.
- `p(\d{6,})(\d{6})` splits the trailing 6 digits as microseconds, the rest as
  seconds → `seconds.microseconds`.
- Workspace URL normalizes to `https://{host}` (drop any path).
- `thread_ts` from the query is a hint used to scan a thread when the message is
  not in channel history.

## Thread handling

- `conversations.history` does not guarantee thread replies; fall back to
  `conversations.replies` keyed on the root `ts`.
- Root `ts == thread_ts`; replies share `thread_ts` but have distinct `ts`.

## Message rendering (priority order)

1. `rich_text` blocks (modern).
2. Block Kit `blocks`.
3. legacy `text` + `attachments`.

All collapse to one Markdown string. Forwarded content: extract
`message_blocks` from attachments; parse `forwarded_threads` from URLs.

### Work Object unfurls (app cards)

App link unfurls (issue trackers etc.) arrive as attachments carrying **only**
`{from_url, id, work_object_entity}` — no classic fields (`text`, `title`,
`fallback`), no blocks, empty top-level `text` — so without a dedicated path
the whole message renders empty. Slack documents only the write side
(`chat.unfurl` entity payloads); the read-back shape below is
reverse-engineered from live payloads:

- `work_object_entity.external_url` — the entity link; `display_type`,
  `app_name`/`product_name` describe it.
- `work_object_entity.layouts.{compact,expanded}` — `title.text`,
  `subtitle.text` (e.g. "Issue EX-123 in TrackerApp"), plus app chrome we skip
  (`header_title`, `hover_subtitle`). The `expanded` layout adds
  `fields.elements[]`: `{label, rich_text}` where `rich_text` is a standard
  rich_text block (status, assignee as `user` elements, links).

Rendered as title(+link), subtitle, then `Label: value` field lines — a
first-class content source in the normal-attachment chunk (before the
`fallback` last-resort), so classic fields and work objects compose if an app
ever sends both.

## Outbound formatting (send/edit)

- Escape `& < >`; promote `@U123` → `<@U123>` mentions.
- Detect bullet (`• - *`) and numbered (`1.`) lists → `rich_text_list` blocks.
  Slack has **no nested-list container**: a sub-list is a sibling block carrying
  `indent` (depth), and `offset` restarts an ordered block's count at `offset+1`.
  So a numbered list interrupted by a sub-list is three sibling blocks, and only
  `offset` keeps 1/2/3 from becoming 1/1/1. Both fields are stored verbatim
  (verified against live Slack), so the conversion is the only thing that has to
  track depth and carry the running count across blocks.
- Plain markdown → `rich_text` structure (preserve mentions, emoji, channel
  refs, inline bold/italic/strike/code).
- Headings, dividers, tables, checklists (live-verified with a user token via
  `chat.postMessage`, `chat.update` and `drafts.create`, 2026-11):
  - `header` takes `level` 1–3 only; 0 or 4+ is `invalid_blocks` ("must be less
    than 4"). `text` is `plain_text`, ≤150 chars. Slack's own `markdown` block
    conversion emits `level: 4` for `####` server-side, unvalidated — a direct
    post can't.
  - `divider` is `{"type":"divider"}`.
  - `table`: `rows` is `[][]cell`, cell = `rich_text` or `raw_text`. `raw_text`
    must be non-empty; a `rich_text` cell with an empty section is fine (used
    for blank cells). Rows must be equal width (`uneven_table_rows_not_allowed`).
    ≤100 rows, ≤20 columns. `column_settings[]` entries must be objects (`{}`
    for unaligned, `null` rejected), `{"align":"left|center|right"}`. Several
    tables per message are accepted.
  - Checklist: `rich_text_list` with `checklist: true`, items carry
    `checked: bool`; `style: "ordered"` is accepted too. Slack's `markdown`
    block conversion forces bullets and adds strike to checked items; we do
    neither.
  - Also accepted from a user token (no Markdown syntax; `--blocks` only):
    `section` with `fields`, `context`, rich_text `date` and `color` elements —
    by `chat.postMessage` and `drafts.update` alike. Rendering (desktop client,
    2026-11-03): table, section fields, context and the color swatch draw
    correctly; a `date` element shows only its `fallback`. A checklist list
    first drew as plain bullets on desktop, but by the evening of 2026-11-03 it
    drew real ticked and unticked boxes on desktop and mobile (nothing
    changed on our side). Opening a draft
    holding table/section/context blocks shows them as read-only cards in the
    composer, and sending it posts them intact.
    An `image` block's `image_url` must be publicly fetchable by Slack: a
    Wikimedia URL was rejected (`invalid_blocks`), GitHub/Google-hosted PNGs
    were accepted.
  - Bot (`xoxb`) tokens are untested for `level`/`table`.
- Upgrade unlabeled links to the chips Slack's composer makes: a same-workspace
  message permalink → a `message_mention` element; any other unlabeled web URL
  (`[url](url)`/`<url>`) → a `link` with a scheme-stripped label + `truncated:true`.
  Labeled links are left as-is. See `cli-design.md` "Inline link chips".

## File handling

- Prefer `url_private_download` over `url_private`.
- Canvas modes (`canvas`/`quip`/`docs`): download HTML → Markdown via a Go
  HTML→MD conversion.
- Infer extension from mimetype/filetype.
- On download failure, surface an `error` field rather than aborting the whole
  command.

## Rate limiting

- Browser path: retry 429 up to 3× honouring `Retry-After`, cap 60s.
- Standard path applies equivalent bounded retry and maps exhaustion to
  `fixable_by: retry`.
- Every 429 emits a structured notice on stderr (`{"notice": ...}`); the
  terminal hit adds a hint about Slack's 1 req/min non-Marketplace tier on
  `conversations.history`/`.replies`.

## Credentials

- Credentials live at `~/.config/app.paulie.agent-slack/credentials.json` with
  Keychain service `app.paulie.agent-slack` (family convention, per `lin`).
  Downloads and the user cache live separately under
  `~/.cache/app.paulie.agent-slack/` (see `architecture.md`).
- macOS Keychain stores tokens; the file stores a `"__KEYCHAIN__"` placeholder.
- The store schema is versioned (version, workspaces[], auth per workspace).
  Each workspace also carries non-secret `team_id`/`user_id` (resolved from
  `auth.test`, backfilled lazily) that key the per-identity cache namespace —
  see `cache-namespacing.md`.
- **Import-only** to start: no interactive setup; tokens arrive via the
  `import-*` / `parse-curl` commands and env vars.
- Legacy migration: another Slack CLI stores credentials at
  `~/.config/agent-slack/credentials.json`; that file seeds a missing store once,
  read-only.

## auth import-desktop (LevelDB)

- Reads Slack Desktop's `Local Storage/leveldb` (Chromium Local Storage) to find
  `localConfig_v2` / `localConfig_v3` (or `reduxPersist:localConfig`), which
  hold the `teams` map with per-workspace `xoxc` tokens.
- The `xoxd` cookie comes from Slack Desktop's separate cookie store, not
  LevelDB.
- Snapshots the LevelDB dir to a temp location before reading, because a running
  Slack Desktop holds the DB lock.
- Uses a pure-Go LevelDB reader (`github.com/syndtr/goleveldb/leveldb`), no cgo.
- macOS candidates: the direct-download build's
  `~/Library/Application Support/Slack`, then the Mac App Store build's sandbox
  container `~/Library/Containers/com.tinyspeck.slackmacgap/Data/Library/Application Support/Slack`.
- macOS 14 (Sonoma) and later block one app from reading another app's
  sandbox container unless the reader has Full Disk Access. The block is TCC
  (privacy control), so it surfaces as `EPERM` ("operation not permitted"),
  not `EACCES`, and applies to root too, so `sudo` doesn't help. The import detects `EPERM`
  and attaches a hint: when the failing path is a container and
  `kern.osproductversion` is ≥ 14, the hint names the App Store sandbox and the
  running macOS version; otherwise it gives a generic privacy-control hint.
  Both say to grant the terminal Full Disk Access and relaunch it, and offer
  `auth import-browser` as the fallback.

The `chrome`/`brave`/`firefox` import paths instead read the same
`localConfig_v2/v3` from the browser's live `localStorage` via AppleScript /
profile parsing.

## Drafts and scheduled messages (`drafts.*`, client API)

Drafts are a **client-only** concept: `chat.scheduleMessage` and
`chat.scheduledMessages.list` reject browser (`xoxc`) tokens with
`not_allowed_token_type`, so on browser auth the desktop client stores a
scheduled message as a **scheduled draft** via the `drafts.*` methods. We do the
same. (No browser draft *editor* — LLM-first; the draft is a data hand-off, not
a UI.)

Methods (all accept `xoxc`):

- `drafts.create` — params: `client_msg_id` (UUID — a non-UUID fails with
  `invalid_client_msg_id`), `blocks` (rich_text — a draft has no plain-text
  field), `destinations` (`[{channel_id, thread_ts?}]`), `file_ids` (required,
  may be `[]`), `is_from_composer`. A **scheduled** draft also sets
  `date_scheduled` (unix). A `thread_ts` inside the destination makes the draft a
  thread reply — verified live: `drafts.create` echoes it back (and fills in
  `broadcast`/`user_ids`), `drafts.list` returns it, and sending the draft
  (`chat.postMessage`/`files.share` with `thread_ts`) posts the reply in-thread.
  This is how Slack itself models a draft started in a thread, so the draft lives
  in the thread across review and through a `--schedule*` promotion.
- `drafts.list` — returns every draft (filter on `date_scheduled`, `is_deleted`,
  `is_sent`); stored `file_ids` and the destination `thread_ts` round-trip on read.
- `drafts.info` — single draft by `draft_id`.
- `drafts.update` — edit; same fields as create plus `client_last_updated_ts`.
- `drafts.delete` — soft-delete (sets `is_deleted`); needs `client_last_updated_ts`.

`client_last_updated_ts` is the client's **current wall-clock** at edit time
(last-writer-wins) — a fresh "now" value wins; the draft's stored
`last_updated_ts` is *not* what the server compares against.

**`is_from_composer` is load-bearing (verified live).** It controls two
independent things:

1. *The compose box.* An `is_from_composer: false` draft pre-fills the channel's
   message input when the input is empty (it backs the input); an
   `is_from_composer: true` draft never touches the input. Both are findable in
   the client's Drafts list.
2. *Dedup.* Slack allows at most **one** `is_from_composer: false` draft per
   target (a second `drafts.create` fails with `attached_draft_exists`) but
   **many** `is_from_composer: true` drafts per target.

We create every hand-off draft as **`is_from_composer: true`**: it never shoves
our text into the user's input box (no accidental send), and many-per-target
means concurrent agents don't collide on a single slot. The cost: our drafts are
then indistinguishable from drafts the user started in-app (no "source" field
exists) — both appear in `drafts.list` — so the CLI addresses a draft by its id
(`Dr…`), treating a target as a convenience only when it resolves to exactly one
draft (otherwise it errors and lists the candidate ids). Draft kinds, by
(`is_from_composer`, `date_scheduled`):

- ours / the user's in-app drafts — `true`, `0` (many per target, id-addressed)
- scheduled messages — `true`, `>0` (many per target, id-addressed)
- a *detached* draft — `false`, `0` (one per target; we never create these, and
  they can't be scheduled — `scheduled_draft_cannot_be_attached`)

**Attaching a file to a draft (verified).** A draft references a file by id, but
`drafts.create` rejects a *pending* upload with `file_not_found` — the file must
be finalized first. Upload the bytes (`files.getUploadURLExternal` → POST), then
`files.completeUploadExternal` with the file but **no `channel_id`**: that turns
the pending upload into a real file *without posting it*, and `drafts.create`
then accepts the id. (Same no-channel `files.completeUpload` step the web client
uses.) Uploads run in parallel; the completion finalizes them.

**Files with blocks on a direct send (verified).** `files.completeUploadExternal`
with a `channel_id` takes `blocks` as well as `initial_comment`, and the posted
message carries both the blocks (header, table, section, context…) and the
files, drawn after them; Slack derives the message `text` from the blocks. Slack
ignores `blocks` whenever `initial_comment` is set, so we send exactly one:
blocks when the text rendered to any, else the plain comment.

**Image blocks from uploaded files (verified).** An `image` block can place an
already-uploaded file inline via `{"slack_file":{"id":"F…"}}`, even one
uploaded unshared (no-channel `completeUploadExternal`). Posting it shares the
file into that conversation (`files.info` → `shares` gains the channel with
`source: "BK_IMAGE"`), so recipients can see it. But the file must be
*processed* first: posting well under a second after the upload completes fails
with `invalid_blocks` / `invalid slack file`. `files.info` shows the state —
`mimetype: ""` and no `original_w` while processing, then `image/png` with
`original_w`/`original_h` and thumbs once ready — so `WaitForImages` polls it
(250ms, 15s cap, then a retry-fixable error). The stored block comes back with
`slack_file.id`, a files-pri `image_url`, and Slack-added
`image_width`/`image_height`/`image_bytes`.

**Sending a draft.** There is no `drafts.send`. A draft that carries files goes
via `files.share` (`draft_id` + comma-joined `files` + `blocks`) — the native
"send message with files" path, which posts and removes the draft in one call
(`chat.postMessage` can't re-attach an already-uploaded file). A fileless draft
posts via `chat.postMessage` carrying `draft_id`, so Slack removes the draft as
part of the post — no separate, raceable `drafts.delete`.

**Promotion (draft → scheduled).** A single `drafts.update` that adds
`date_scheduled` flips a draft to a scheduled message in place (verified): same
`draft_id`, it moves from the plain `list` to the scheduled `list`, re-sending
`file_ids` so attachments survive to delivery. This backs
`message draft send --schedule/--schedule-in`.

**Completion cache.** `drafts.list` write-warms a "drafts" completion category
(ids + text) so the shell can suggest draft ids. Like the scheduled-id cache, it
is *not* part of `cache warm` (which sweeps stable resolution data —
users/channels/usergroups), and stale ids (sent, deleted, or promoted) age out
at the category TTL rather than being actively evicted: a completion that offers
a gone id simply errors gracefully when used.

Human-in-the-loop is the `--yes` gate on destructive mutations (see
`cli-design.md`).

## Renaming a conversation (`conversations.rename`)

One method renames channels and names group DMs. Slack's own client uses it
for the group DM "name this conversation" dialog, and it was checked against
a real group DM with a browser token.

- Params: `channel`, `name`. The response carries the updated `channel`.
- A group DM takes a free-form name (spaces, capitals and punctuation kept),
  unlike a channel's lowercase-and-hyphens rule. Slack picks the rule from the
  conversation's kind, so the CLI passes the name through and lets Slack
  reject it (`invalid_name_specials`, `invalid_name_maxlength`, `name_taken`,
  `not_authorized`, …).
- A named group DM reports `properties.has_custom_mpdm_name: true` in
  `conversations.info`, and its `name` is the custom title rather than the
  `mpdm-a--b--c-1` slug.
- Slack posts a `channel_name` line ("renamed the conversation from … to …")
  that every member sees — the reason `channel rename` is gated.
- Unverified: Slack's client clears a custom name by sending an empty `name`,
  while the public docs list `invalid_name_required` for that. `channel
  rename` rejects an empty name until the server behaviour is confirmed.
- Unverified: whether a bot or `xoxp` token may rename a group DM; only the
  browser-token path was exercised.

## Deliberate divergences

The broader behavior and output decisions (NDJSON lists, compact channel/user
projections, download policy, no first-run browser auto-extraction, `--yes`
scope, `file download` / `api call` additions) are recorded in `cli-design.md`.

## Emphasis has two dialects, and they disagree

Outbound we read **CommonMark**: `*` may open mid-word (`foo**bar**baz` bolds
`bar`), `_` may not (so `snake_case_word` survives). Inbound we read **Slack
mrkdwn**, whose parser will not open a delimiter that follows a word character
— so `2*3 and 4*5`, `src/*.go`, and `a~b` are literal text on screen.

Applying the outbound rule inbound invented emphasis Slack never displayed,
across arithmetic, globs, paths, and tilde-bearing identifiers; it also turned
`**hi**` into `***hi***`. RE2 has no lookaround, so the inbound patterns capture
both boundaries and the replacement repeats until the text settles — a match
consumes the trailing boundary that the next adjacent run needs as its leading
one.

Two consequences worth stating:

- **An escaped marker forces the rich_text path.** Stripping the backslash is
  only half the job: the result travels in the `text` field, which Slack parses
  as mrkdwn, so a bare `*literal*` arrives **bold**. The escape is honoured
  here and undone on arrival unless the characters ride as inert rich_text.
- **A styled run crossing a newline is wrapped per line.** Slack emits one
  element for a bold run spanning a line break; wrapping it whole yields
  `*a\nb*`, which the inbound converter refuses (delimiters do not span lines)
  — losing the emphasis and injecting two literal asterisks.

## User IDs on Enterprise Grid

Slack issues both `U…` and `W…` user IDs; `W…` belongs to Enterprise Grid and
Slack Connect users. One rule (`render.IsUserID`) covers both, everywhere.

They diverged once, and the failures were silent rather than loud: mention
rendering accepted `W…` while target parsing did not, so a `W…` target fell
through to *channel-name* resolution (`#W01ENTERPRISE`), `ResolveUserID` treated
it as a handle, and a `W…` reactor was filtered out of `reactions[].users`
leaving only a count that no longer matched.

Worth recording because it is an easy assumption to make: a separate Slack CLI
(stablyai/agent-slack) carried the same `^U[A-Z0-9]{8,}$` rule and corrected it
in July 2026. Two implementations arrived at the same wrong shape
independently, which is a good reason to treat every id predicate here as
suspect until it has been checked against a real Enterprise Grid id.

## Referenced-entity resolution / caching

- A rich_text mention carries only the bare id (`{user_id}`/`{channel_id}`/
  `{usergroup_id}`, no label — verified), so making `<@U…>`/`<#C…>`/`<!subteam^S…>`
  mentions legible means resolving each id.
- `--resolve` expands every referenced user, channel, and usergroup into
  `referenced_users`/`referenced_channels`/`referenced_usergroups` maps. Modes:
  `none` (off), `cached` (cache-only, never fetch), `auto` (cache then fetch
  misses unless the category's completeness sentinel is fresh — then a miss is
  authoritative and skipped; prints a stderr `cache warm` hint when it fetched),
  `fresh` (bypass cached reads). **`auto` is the default for message get/list and
  search**; `members` lists default to `none` (bulk expansion stays opt-in).
  Fetches: users via users.info, channels via conversations.info (per id),
  usergroups via one usergroups.list. Unresolved ids are omitted. `search`
  resolves all three too (it maps --resolve to cache-then-fetch / bypass, so its
  `cached` is effectively cache-then-fetch — the cache-only nuance is get/list-only).

## Workflow and update behavior

- Workflow form-field submission is supported.
- Form submission follows the real client's sequence (verified against a
  captured browser session): `workflows.triggers.trip` → wait for the
  `view_opened`/`view_push` RTM event → `views.get` for the authoritative
  view (the push payload can be a stub when several clients share the
  session; the fetch is best-effort with the event view as fallback) →
  `views.submit`. There is **no** finalization call after `views.submit` —
  its response is the final word.
- `views.submit` success returns `{"ok":true,"view":null,"response_action":
  "clear"}`. Validation failures are **also** `ok:true`, with
  `response_action: "errors"` plus a block_id-keyed `errors` map (the Block
  Kit modal contract). The CLI maps those to real errors; bare `ok` is never
  treated as success. Block ids are mapped back to field titles best-effort.
- Form state entries must mirror each rendered element's type: the builder's
  "Rich text composer" (and long/paragraph fields) render as
  `rich_text_input` and expect a `rich_text_value` document, not a
  `plain_text_input` value; selects/radio/checkboxes expect the element's
  option object(s) copied verbatim (`selected_option(s)`, full `text` object
  included); datepicker expects `selected_date` (`YYYY-MM-DD`). Mismatched
  shapes are rejected only via `response_action: "errors"`.
- Workflow form views set `notify_on_close: true`, so `views.close` cancels
  the tripped run. The CLI uses this deliberately: when submission is
  abandoned after tripping (unsupported field type, unmatched option,
  Slack-side rejection), it closes the view rather than leaving a dangling
  modal on the user's other clients.
- The real client mints a fresh `web-<millis>` `client_token` per call (trip
  and submit tokens differ within one submission) — tokens do not correlate
  the flow, so the CLI's per-call `cli-<millis>` tokens are equivalent.
- `--debug` logs every received RTM frame (token-redacted, truncated), which
  is the only visibility into the push events driving this flow.
- There is no self-update command.

## Pressing a message's buttons (`blocks.actions`, client API)

- **Unverified request shape.** No real press has been captured. The form
  follows a captured modal-button press (bolt-js issue #300: `service_id`,
  `service_team_id`, JSON-string `actions` and `container`, `client_token`)
  with the `container` Slack documents in the `block_actions` payload it
  hands apps for a message: `{type:"message", message_ts, channel_id,
  is_ephemeral}`. `service_id` is the message's `bot_id`, else `app_id`;
  `service_team_id` is `bot_profile.team_id`, else `team`. Capture a press in
  devtools to confirm before relying on edge cases.
- Each `actions[]` entry echoes the element: `block_id`, `action_id`,
  `type`, and its `text`/`value`/`style` when present.
- Outcome is judged by **re-reading the message**, not by socket frames:
  edits/deletes are only verified on the event socket, and classic RTM is
  silent for channels the user has not joined. RTM frames are used as cues to
  re-read early, and for `view_opened`/`view_push` (verified on RTM via the
  workflow form flow). A not-found re-read must repeat before it counts as a
  delete, since the lookup cascade reads a failed fallback as "not there".
- Frames read before the press are dropped, and a view from a different
  `app_id` than the message's is ignored — an edit already in flight or a
  modal on another client is not the press's response. The press waits for
  RTM's `hello` (3s cap) so a fast app's form is not missed.
- After the first response the watch continues for a 1s grace window: an
  app that updates its card and opens a form must not leave the form open on
  the user's other clients. Opened views are fetched with `views.get`,
  described, and closed with `views.close`; `closed` reports Slack's answer.
- A menu or picker press carries the choice under the element type's own key
  (`selected_option`, `selected_options`, `selected_date`, `selected_time`,
  `selected_user(s)`, `selected_conversation(s)`, `selected_channel(s)`) —
  the same keys and shapes as a `views.submit` state entry, so one builder
  (`elementvalue.go`) serves workflow forms, app forms, and menus.
- **App forms** (`--field`) differ from workflow forms: there is no schema,
  so the view's own input blocks are the form, matched by label and keyed by
  `block_id` (apps reuse one `action_id` across blocks). They often arrive
  pre-filled, and `views.submit` replaces the whole state, so the submission
  starts from the view's `state.values` (as `views.get` returns it), else
  each element's `initial_*`, and lays the named fields over it. A required
  field still empty is an error before anything is sent. A response_action of
  `update`/`push` means a further step opened; it is closed and reported.
- Once `blocks.actions` is sent nothing is retryable (a retry presses
  again): a transport failure on the press itself becomes agent-fixable with
  a "check before pressing again" hint, and failures while watching become
  `warnings` (outcome `unknown` when no re-read of the message succeeded,
  since a card change cannot then be ruled out). A failed form submission
  keeps its hint in `view.error`: "may have been submitted" is what stops a
  second one.
- A view only counts if it is from the message's app (`app_id`, else
  `bot_profile.app_id`); a pushed stub without one is accepted.

## The event socket (`client.getWebSocketURL`)

The web client does not poll for new messages: it renders its message pane from
a long-lived WebSocket, and after a `chat.postMessage` it makes no history call
at all. This is the transport a `message await` / `message stream` would be
built on. Verified against a captured browser session.

- **Slack's push transports are unavailable to us.** The Events API needs a
  publicly reachable request URL and an installed app; Socket Mode needs an
  app-level `xapp-` token with `connections:write` plus a bot token. Both are
  app artifacts that cannot be derived from a browser session, and both would
  give bot visibility rather than the user's own view. The event socket is the
  browser-auth equivalent.
- **The modern client does not call `rtm.connect`.** It calls
  `client.getWebSocketURL`, which returns `primary_websocket_url`,
  `fallback_websocket_url`, `routing_context`, and `ttl_seconds: 604800` — a
  week, so the endpoint is worth caching rather than re-fetching per connect.
  (`rtm.connect` still works on `xoxc` and still backs the workflow form flow;
  its URL is short-lived and single-use.)
- The client assembles the connect URL itself, appending `token`,
  `sync_desync=1`, `slack_client=desktop`, `start_args`, `flannel=3`,
  `lazy_channels=1`, `no_query_on_subscribe=1`, `batch_presence_aware=1`, and
  `gateway_server=<routing_context>`. `start_args` carries `connect_only=true`,
  which suppresses the boot payload — events only.
- **No subscription is required.** `lazy_channels` / `no_query_on_subscribe`
  suggest the server expects the client to declare interest per conversation,
  but a 15-minute capture that sent nothing except keepalive pings received
  messages, edits, bot posts, reactions and typing across both channels and
  DMs it had never named. A consumer can connect and listen.
- The socket survives at least 15 minutes on a 30s client ping (each answered
  with `pong`). `reconnect_url` is pushed periodically — a pre-authorized URL
  to reconnect with, so a long-lived consumer need not re-fetch
  `client.getWebSocketURL`.
- Socket `message` frames carry `blocks` (rich_text) alongside `text`, and —
  unlike the Events API's payloads — **no `channel_type`**. Conversation kind
  has to come from the id prefix.

Three shapes will silently corrupt a naive consumer, and
`mockslack.DefaultEventScript` models each:

- **A thread reply arrives as two frames.** The reply itself (`message` with
  `thread_ts`), and then `message_replied` — the *parent* message re-sent with
  updated `reply_count` / `latest_reply` / `reply_users`. Treating every
  message-typed frame as new activity re-emits the parent as though it had
  just been posted.
- **A bot message has no `user` field.** `subtype: bot_message` carries
  `bot_id` / `username` / `bot_profile` / `app_id` instead. Keying on `user`
  drops app output entirely — which is most of what an agent waits on.
- **Edits and deletes are message-typed with `hidden: true`** and no text of
  their own (`message_changed` nests `message` + `previous_message`;
  `message_deleted` carries only `deleted_ts`).

The rest is bookkeeping from the user's other clients that looks like activity
but carries none — `im_marked`, `badge_counts_updated`,
`clear_mention_notification`, `update_global_thread_state`, `thread_subscribed`,
`user_invalidated`, `dnd_invalidated`, `activity/activity_updated`,
`activity/activity_deleted`, `file_view_ready` — plus `desktop_notification`,
which duplicates content the message frame already delivered (and puts the
message's ts in `msg`, not `ts`). Over 15 minutes these outnumbered actual
messages roughly 15:1, so a stream must filter rather than forward.
- The client's own incremental fetch is `conversations.history` with `oldest`,
  `inclusive=true`, `ignore_replies=true` and an `_x_reason` of
  `message-pane/requestHistory` — i.e. the cursor pattern a polling fallback
  would use, on the workspace client endpoint, where the 1 req/min
  non-Marketplace tier does not apply.
- **Your own DM publishes no socket events at all.** Verified from both ends:
  messages sent to it from the Slack client and via `chat.postMessage`, plus a
  reaction, an edit, and a thread reply, produced zero frames — while a passive
  capture over the same window carried traffic from other conversations. The
  same API send to a real DM comes straight back on the socket, so this is the
  conversation, not the send path. Presumably Slack has nobody to notify and
  the client renders "note to self" locally. `message await`/`stream` therefore
  need `--poll` for that one conversation.
- The `client.getWebSocketURL` response carries a **fallback gateway** as well
  as the primary. It is dialed when the primary refuses, so one gateway's
  outage does not end a run.
- **`reaction_added` frames carry `item_user`** — the author of the message
  reacted to — alongside `user` (the reactor), `item.{channel,ts}` and
  `event_ts`, but **no `thread_ts`**. Verified live (2026-09-30). This is what
  lets a conversation await count a reaction on the caller's own message; the
  thread has to come from having seen that message.
- **History does not date reactions.** `conversations.history` and
  `conversations.replies` include `reactions: [{name, users, count}]` by default
  (no `include_all_metadata` needed), with no per-reaction timestamp. A reaction
  on a message posted at or after a cursor is provably newer than the cursor;
  one on an older message cannot be distinguished from one that was already
  there.
- `conversations.history`'s `oldest` is **exclusive** unless `inclusive=true`.
- Reaction names arrive with the reactor's skin tone attached
  (`+1::skin-tone-3`). One normalizer (`render.NormalizeReactionName`) serves
  every command that takes an emoji, so `message react` and
  `message await --reaction` accept the same inputs — including unicode.
- Two methods worth using for a stream that are not wrapped yet:
  `client.counts` (per-conversation latest ts + unread state in one call — the
  cheap way to find *which* conversation moved) and `messages.list`
  (`message_ids: [{channel, timestamps[]}]` — batch fetch of specific messages
  across channels, for reconnect gap-fill).
