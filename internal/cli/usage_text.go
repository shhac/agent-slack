package cli

// Static LLM-facing help content for `usage` and `<domain> usage`, split out
// from the command wiring in usage.go so doc edits do not churn the wiring.

const usageText = `agent-slack: Slack CLI for AI agents. JSON in, JSON out, no interactivity.

COMMANDS
  auth       list | test | add | set-default | remove | import-desktop |
             import-browser <name> | parse-curl
  message    get | list | send | edit* | delete* | react add/remove |
             draft create/list/get/edit/send/delete* | scheduled list/cancel*
  channel    list | get | members | new* | rename* | invite* | mark
  user       list | get | dm-open
  usergroup  list | get | members — workspace subteams (@group)
  emoji      list | get | search | add* | remove* — workspace custom emoji
  search     all | messages | files
  workflow   list | preview | get | run
  canvas     get
  unreads    (top-level) unread messages across channels/DMs/threads
  later      list | save | complete | archive | reopen | remove | remind
  file       download <F…> — point-pull a file seen in any output
  cache      info | warm | purge — inspect, pre-fill, or clear the cache
  config     get | set | list | unset — persist settings (cache TTLs)
  api        call <method> — raw Slack API escape hatch
  usage      this overview; '<domain> usage' has per-domain detail
  * = destructive: requires --yes, otherwise returns what WOULD happen

TARGETS
  Most message commands take a <target>: a Slack permalink
  (https://…/archives/C…/p1770165109628379 — quote it, '&' breaks shells),
  #channel / channel / C…, or U… for DMs. Channel-name/ID targets need
  --ts "<seconds>.<micros>" to name a specific message.

OUTPUT
  Lists are NDJSON: one object per line, then meta lines like
  {"@pagination":{"next_cursor":"…"}} and {"@referenced_users":{…}}.
  Get (single + multi). 'get <id>...' takes one or more ids and returns one
  result per id, in input order. Default output is NDJSON: one line per id —
  the record, or {"@unresolved":{"id","reason","fixable_by","hint"?}} for an id
  that couldn't be resolved (e.g. not found / bad id). --format json|yaml
  collapses to one {"data":[…],"@unresolved":[…]} envelope. A single
  'get <id>' is just the one-element case (NDJSON one line by default; pass
  --format json for the pretty object). Item-level misses stay on stdout and
  exit 0; only a command-level failure (auth, network) goes to stderr with
  exit 1 and empty stdout.
  --format json|yaml|jsonl overrides.
  channel/user lists are compact projections; --full returns raw payloads.
  The message body field is 'content', NOT 'text': one rendered-Markdown
  string merging Slack's raw text, blocks, and attachment/app-card unfurls.
  A message without 'content' has no text body — re-fetching another way
  won't reveal more (message get --full adds the raw API message as 'raw').
  Buttons, menus, and pickers an app listens on are in 'actions'
  [{block_id,action_id,type,text?,style?,url?,options?,confirm?}] — content
  keeps only link buttons. List rows carry option_count instead of options;
  message get lists the labels. 'message action' presses one.
  Bodies truncate with a trailing … at --max-body-chars
  (message 8000, search/later/unreads 4000, canvas 20000; -1 = unlimited).

CHAINING
  message get/send output a permalink; list rows carry channel_id + ts that
  chain into message get --ts. File metadata carries F… ids for
  'file download'. message reads resolve referenced users/channels/usergroups
  into referenced_* maps BY DEFAULT (--resolve auto: cache, fetch misses, hint to
  'cache warm'); --resolve none turns it off, cached is cache-only, fresh refetches.
  --include-reactions opts into reactions.

CACHE
  Awkward resolutions (channel name→ID, @handle→ID, profiles, workflow
  metadata) are cached per identity under
  ~/.cache/app.paulie.agent-slack/<team_id>/<user_id>/ (downloads and emoji
  images nest there too), so re-auth as a different user never reads the prior
  user's data. Never message bodies. get/list serve from cache within a short window
  (5m); completions/resolution use longer TTLs. --no-cache bypasses;
  --refresh-cache re-fetches but still writes. Tune TTLs via --cache-ttl,
  AGENT_SLACK_CACHE_TTL[_<CATEGORY>], or 'config set cache.ttl.<cat>'.
  'cache info' / 'cache purge' inspect and clear it; 'cache warm
  [users|channels|usergroups|emoji]' pre-fetches list endpoints (paced, streams
  JSONL) so completions/resolution are instant and offline (and --resolve auto
  is free), and arms a completeness sentinel — within cache.ttl.*-complete (30m)
  a later miss is authoritative (no remote lookup); --refresh-cache bypasses it.
  'cache warm --stale-only' re-warms only categories whose sentinel has lapsed.

GLOBAL FLAGS
  -d, --debug            Log HTTP request/response trace to stderr.
  -t, --timeout <ms>     Per-request HTTP timeout in milliseconds (default 30 000).
  -f, --format <fmt>     Output format: json|yaml|jsonl (overrides default NDJSON/JSON).
      --workspace <sel>  Workspace alias, URL, or unique substring (multi-workspace
                         setups; several aliases may hold the same workspace).
      --full             Return fuller API payloads where supported.
      --no-cache         Bypass the resolution cache entirely (no read, no write).
      --refresh-cache    Ignore cached reads but still write fresh entries.
      --cache-ttl <dur>  Override every cache TTL (e.g. 30m, 2h, 0 to disable reads).
      --images <mode>    Draw custom emoji as inline images in --format transcript:
                         off (default), auto (on a Kitty-graphics TTY —
                         Ghostty/kitty/WezTerm), or on (force). Hidden, human-only;
                         the machine/LLM path stays plain at off/auto.
      --hyperlinks <m>   Render links as OSC 8 terminal hyperlinks in --format
                         transcript: off (default), auto (on a TTY), or on (force).
                         Hidden, human-only; off/auto keep the piped/LLM path plain.

ERRORS
  Single JSON object on stderr: {"error","fixable_by","hint"?,"retry_after_seconds"?}.
  fixable_by=agent → fix the input and retry; human → credentials/permissions
  need a person; retry → transient failure, wait and re-run (retry_after_seconds
  gives the recommended back-off when present). Non-fatal notices also go to
  stderr as {"notice","hint"} (e.g. Slack rate-limit throttling) — distinguish
  by key ("error" vs "notice"), not by stream.

AUTH
  Stored per workspace (OS keychain where available). Setup: 'auth
  import-desktop' (or import-browser <name>, parse-curl, add; 'auth
  add --form' opens a native dialog so a human can enter a token without it
  ever appearing in chat). Env override: SLACK_TOKEN
  (+ SLACK_COOKIE_D + SLACK_WORKSPACE_URL for xoxc browser tokens).
  Multiple workspaces: pass --workspace <alias> or 'auth set-default <alias>'.
  Expired browser tokens self-heal from Slack Desktop mid-command.

Run 'agent-slack <domain> usage' for detailed per-domain documentation.
`

var domainUsage = map[string]string{
	"message": `agent-slack message — read and write messages.

GET    message get <target> [--ts …] [--thread-ts …]
       One message + thread summary {ts,length} + permalink. The body is the
       'content' field (rendered Markdown merging text, blocks, and
       attachment/app-card unfurls; there is no 'text' field). Files
       auto-download to the cache dir (paths in files[].path; --no-download
       skips). Interactive elements (buttons, menus, pickers) are listed in
       'actions' with their block_id/action_id, label, options, and any
       confirm warning. Flags: --max-body-chars 8000, --include-reactions,
       --resolve none|cached|auto|fresh. --full adds 'raw': the API message
       (text, blocks, attachments) beside the compact one.
LIST   message list <target>
       Channel or U…/@handle target → recent history (DM auto-opens for a
       user; --limit 25 max 200, --oldest, --latest), chronological NDJSON
       + {"@channel_id":…} meta line.
       Thread permalink or --thread-ts/--ts → the whole thread (rows drop
       channel_id/thread_ts; they're in meta lines). Reaction filters:
       --with-reaction/--without-reaction (repeatable, need --oldest).
       Files are metadata-only unless --download.
WAIT   message await <target> [--since <ts>] [--timeout 5m] — block for the
       next message (or reaction with --events reaction) and print
       {received,cursor,waited_ms,event,skipped?} as JSON. Pass --since with
       the ts a send returned so a reply that already arrived is still found;
       it is exclusive. A timeout exits 0 with received:false plus a cursor.
       Multi-turn: --conversation <root ts> every turn, --since <last cursor>.
       message stream [--channel …] [--duration 10m] streams the same records
       as NDJSON with a per-channel-cursor @summary; with --conversation it
       follows one conversation gaplessly (run it in the background). See
       'message usage'.
TEXT   --format transcript is the human-readable rendering (plain text on
       stdout, errors still JSON). Conversations (message get/list) read as a
       chronological transcript: a "──── <date> (<zone>) ────" divider opens
       each day; headers carry the time only. Consecutive messages from one
       author within 5 min collapse under a single header; thread replies
       render as a ├─/└─ tree (message get adds a thread/permalink footer).
       Grouped commands (unreads, later list, message/channel/user/usergroup
       list+get) render a "──── summary ────" digest; canvas get prints the
       canvas Markdown body. Available wherever a command lists --format
       transcript in its own usage.
       Mentions resolve INLINE to names: <@U…>→@name, <#C…>→#channel,
       <!subteam^S…>→@group, slack:// user/channel deep-links to their label, and
       <!date^…> to its formatted text — under --resolve (default auto; none
       leaves ids bare), the same cache-controlled machinery as the JSON
       referenced_* maps. unreads/later/drafts accept --resolve too.
       --tz <Local|UTC|IANA> sets the displayed zone (default Local, honors
       $TZ); --with-ids appends each message's ts id to the header.
       --color <auto|always|never> is a global flag styling all output incl.
       JSON (default auto: on only when the stream is a TTY, honoring NO_COLOR
       and TERM=dumb — so the piped/LLM path stays plain).
       --images <off|auto|on> draws custom emoji as actual images: off (default),
       auto (on a Kitty-graphics TTY — Ghostty/kitty/WezTerm), or on (force).
       Hidden; off/auto keep the piped/LLM path plain.
       --hyperlinks <off|auto|on> renders [label](url) links as OSC 8 terminal
       hyperlinks: off (default), auto (on a TTY), on (force). Hidden; off/auto
       keep the piped/LLM path plain.
SEND   message send <target> [text] [--thread-ts …] [--reply-broadcast]
       Targets: #channel, C…, U… (DM auto-opens), or a permalink (replies in
       that thread). Text is standard Markdown: **bold**, *italic*/_italic_,
       ~~strike~~, __underline__ (extension), inline + fenced code, [label](url),
       - bullets, 1. numbers, > quotes; backslash escapes a literal marker.
       Indent a list item to nest it (any depth; a sub-list does not restart
       the numbering of the ordered list it interrupts).
       # / ## / ### headings (Slack's three sizes; a heading with a link or
       mention is sent as a bold line), --- dividers, GFM | pipe | tables |
       (header + |---| row; :-- :-: --: align), - [ ] / - [x] checklists, and
       ![alt](src "title") images on their own line — src is a local image
       file (uploaded on send), an https:// URL, or a Slack file id (F…).
       For links use [label](https://…) when it has a natural name; an unlabeled
       link ([url](url) or <url>) renders as Slack's inline link chip (the
       scheme-stripped pill the composer makes from a pasted URL). A same-workspace
       message permalink (unlabeled, or bare in text) becomes a message-reference
       chip. A truly bare URL in text does not auto-link.
       Mentions: @here/@channel, @U… ids, and @name / @group handles all resolve.
       #channel-name resolves to a channel link (a known channel only; "# " is a
       heading, and all-digit "#5" refs are left alone).
       --slack-markdown interprets text as Slack mrkdwn (*bold*, <url|label>).
       --attach <path> (repeatable; multiple files share one message and the
       text — formatting, tables and all — becomes their single comment;
       combines with --blocks), --blocks <file|-> raw Block Kit
       (sent verbatim — mentions as <@U…>, mrkdwn not Markdown; the text arg
       becomes the notification fallback),
       --schedule <iso8601-with-tz|unix>, --schedule-in <30m|2d|tomorrow 9am>.
       --forward <permalink> forwards that message (text becomes an optional
       comment); same workspace only — a cross-workspace URL is a link, not a
       forward. Browser (xoxc) auth posts a native forward card; other tokens
       fall back to a permalink unfurl (permission-scoped to the source channel).
       Output includes ts + permalink. Reads (get/list/search/unreads/later)
       return Markdown too; --slack-markdown keeps native Slack mrkdwn.
DRAFT  message draft create <target> [text] [--blocks <file|->] [--forward <permalink>] [--attach <path>] [--thread-ts <ts>]
       message draft list | get <target|id> | edit <target|id> [text] | send <target|id>
       --attach (repeatable) attaches files to the draft beside its blocks;
       combines with --blocks.
       --thread-ts <ts> drafts a thread reply (or pass a message permalink as the
       target); edit keeps the thread unless --thread-ts overrides it.
       message draft delete <target|id> --yes   (destructive)
       LLM→human hand-off (browser auth): save a draft for the user to review
       and send. create returns a draft id; drafts are many-per-target, so
       get/edit/delete/send take an id or a target (when it has just one).
       'send' posts the draft now (with files) then removes it, or with
       --schedule <iso8601|unix> / --schedule-in <30m|2d|…> promotes it to a
       scheduled message instead.
EDIT   message edit <target> [text] --yes     (destructive)
       add/remove attachments with --attach <path> / --remove-attachment <F…>
       (repeatable); text becomes optional when only changing attachments.
       Get attachment ids from 'message get' (files[].id).
DELETE message delete <target> --yes          (destructive)
ACTION message action <target> [label] --yes  (gated: runs whatever the app wired)
       Presses a button on an app's message, as clicking it in Slack does.
       Pick it by label or action_id (see 'actions' in message get);
       --action-id / --block-id disambiguate. Link buttons are refused (fetch
       the url). Browser auth only. Without --yes it previews the button, the
       app, and any confirm warning Slack would have shown.
       Menus and pickers need --value: an option label or value, YYYY-MM-DD,
       HH:MM, or U…/C… ids (comma-separate several).
       --field 'Title=value' (repeatable) fills the form the press opens, by
       field label; unnamed fields keep their current (pre-filled) values.
       view.submitted / view.error report how it went.
       Prints {pressed, channel_id, ts, action, outcome, message?, view?,
       warnings?}; outcome is message_updated | message_deleted | view_opened
       | none | unknown | unobserved, judged by re-reading the message for up
       to --wait (5s; 0 presses without watching). A form the app opens
       without --field is described (view.fields, with current values) and
       closed — press again with --field to fill it. Never re-press on 'none' or
       'unknown' — check with message get first. Replies the app posts are
       not reported: follow with message await.
REACT  message react add|remove <target> <emoji>   (:rocket:, rocket, or 🚀)
SCHED  message scheduled list [--channel …] [--cursor …]
       message scheduled cancel <id> [--channel <…>] --yes   (destructive)
       Browser auth: scheduled messages are drafts (cancel by id, no
       --channel). Bot/user tokens: --channel required to cancel.
AWAIT  message await <target> [--since <ts>] [--timeout 5m] [--thread-ts <ts>]
       Blocks until the next matching event, then prints one JSON object:
       {received, cursor, waited_ms, event, skipped?}.
       ASK-AND-WAIT (the main use): send, then await with --since <the ts the
       send returned> and --events message,reaction. That one call catches all
       three ways a human answers — a channel message, a reply threaded on
       your message, or an emoji reaction on it:
         ts=$(agent-slack message send "#team" "proceed?" | jq -r .ts)
         agent-slack message await "#team" --since "$ts" \
           --events message,reaction --timeout 30m
       A permalink/--thread-ts target awaits inside that thread instead. A
       channel target excludes threads started before the conversation root
       (--include-thread-replies opts in); replies in the root's thread, or in
       a thread on any later message, always count.
       CONVERSATION (multi-turn): --conversation <root ts|permalink> names the
       message that started it — same value every turn — and --since is the
       previous result's cursor (never your own reply's ts). Replies in the
       root's thread or a thread on any later message, channel messages, and
       reactions on the root or on YOUR messages in the conversation all count; without --conversation the
       root is the --since message, which is only right on the first turn:
         agent-slack message await "#team" --conversation "$root" \
           --since "$cursor" --events message,reaction --timeout 2h
       A reaction that landed before the await began is read back from
       history: "caught_up":true, no event_ts, and the message's full
       "reactions" list (several share one cursor; the first is returned).
       Only reactions on messages at/after --since can be caught up — use a
       background 'message stream --conversation' for a gapless loop.
       Your own messages are out of scope (never in skipped) unless
       --include-self.
       --since <ts> is EXCLUSIVE and closes the send→wait gap: pass the ts
       'message send' returned, or a previous call's cursor, and a reply that
       arrived before this command started is still found.
       A timeout is NOT an error — exit 0 with {"received":false} and a cursor
       to resume from. 'skipped' lists in-scope events the filters excluded,
       so a rejection is never mistaken for silence; 'skipped_truncated' means
       more were excluded than listed, and the cursor stopped before them.
       --events message|reaction|edit|delete (default message, comma list).
       Reactions match ANY name by default (approval is ✅ ✔️ ☑️ 👍 …, so
       judging intent is the caller's job); --reaction narrows, ignoring skin
       tones. --from <@handle|U…|B…>, --include-self, --exclude-bots.
       --poll reads history on an interval instead of the socket. Needed for
       YOUR OWN DM, which publishes no socket events at all (verified: neither
       client nor API sends produce a frame there), and useful for debugging.
       --poll-interval tunes the cadence (default 15s, floor 250ms). Awaiting
       your own DM implies --include-self, since every message there is yours.
       Browser auth streams live; a bot/user token falls back to polling
       conversations.history (slower, rate-limited) with a stderr notice —
       messages only, since history carries no reactions/edits/deletes, so
       those kinds are refused on a bot token rather than waited on forever.
       The result carries stopped_by (and gaps) so a lost socket is
       distinguishable from nobody answering.
STREAM message stream [--channel <…>] [--duration 10m] [--max-events N]
       [--idle-timeout <dur>]
       WATCH-A-CHANNEL (the main use): tail an alert/deploy channel live.
       App output counts as messages and arrives with author.bot_id:
         agent-slack message stream --channel "#alerts" --duration 30m \
           --idle-timeout 10m
       NDJSON of the same event records await returns, ending with an
       {"@summary":{cursors:{<channel>:<ts>},events,stopped_by,…}} meta line.
       stopped_by: max-events|idle-timeout|duration|cancelled|reconnect-failed
       — a lost socket is NOT a cancellation. 'gaps' > 0 means a reconnect
       could not be caught up and events may be missing.
       Cursors are PER CHANNEL — gap-fill is per conversation. Without
       --channel, every conversation you can see is streamed. Always bounded.
       Browser auth only. --since only with --conversation: resuming N
       conversations from one scalar would fan out unboundedly.
       FOLLOW-A-CONVERSATION: --channel <c> --conversation <root>
       --since <root|cursor> catches up, then streams the same answers await
       would match (thread replies, channel messages, reactions on the root or
       your messages in it) for the whole run — one socket, no gap between
       turns. Run it in the background with a long --duration and an
       --idle-timeout, and reply with 'message send --thread-ts <root>'.
       Both commands drop the socket's bookkeeping traffic (typing, read
       marks, badges, presence) and never re-emit a thread's parent when a
       reply arrives. Bot posts count as messages and carry author.bot_id
       instead of author.user_id.`,

	"channel": `agent-slack channel — conversations.

LIST   channel list [--user U…|@handle] [--all] [--limit 100] [--cursor …]
       Default: the authed user's conversations. Compact rows: id, name,
       is_private/is_im/is_mpim, is_member, num_members, topic; --full = raw.
GET    channel get <channel…> [--full] — channel metadata. 'get <id>...' NDJSON
       default: one record or {"@unresolved":{id,reason,fixable_by}} per input
       in order; item-level miss → exit 0. --format json → object (one id) or
       {"data":[…],"@unresolved":[…]} envelope (several).
       channel list/get also take --format transcript: a human digest of
       #name/@dm headlines with member/private/archived/member badges.
MEMBERS channel members <channel> [--resolve none|cached|auto|fresh] [--limit] [--cursor]
       Who is in the channel: user ids (chain into 'user get'), or profiles
       with --resolve cached/auto/fresh.
NEW    channel new --name <name> [--private] --yes        (requires --yes)
RENAME channel rename <channel> --name <name> --yes       (requires --yes)
       Renames a channel, or sets a group DM's custom name (the title every
       member sees; spaces and capitals kept). Slack applies the naming rules
       for the conversation's kind. Output: {channel:{id,name,…}}.
INVITE channel invite --channel <…> --users "U…,@a,b@x.com" --yes
       --external sends Slack Connect email invites
       (--allow-external-user-invites lets invitees invite others).
       Output: invited/already-in/unresolved lists.
MARK   channel mark <target> [--ts …] — mark read up to a message.`,

	"user": `agent-slack user — directory.

LIST     user list [--limit 200] [--cursor …] [--include-bots]
         Compact rows: id, name (handle), real_name, display_name, email,
         title, tz, dm_id (open DM channel if one exists).
GET      user get <U…|@handle|email …> — 'get <id>...' NDJSON default: one
         record or {"@unresolved":{id,reason,fixable_by}} per input in order;
         item-level miss → exit 0. --format json → object (one id) or
         {"data":[…],"@unresolved":[…]} envelope (several).
DM-OPEN  user dm-open <users…> — open a DM or group DM (max 8); returns
         dm_channel_id to send into.
         user list/get also take --format transcript: a human digest, one
         @handle per line with name/title/tz and bot/deactivated/DM-open tags.`,

	"usergroup": `agent-slack usergroup — user groups (subteams, @group).

LIST     usergroup list [--include-disabled] [--limit 200] [--cursor …]
         Compact rows: id (S…), handle, name, description, user_count, and
         channels/groups (the group's DEFAULT channels/subteams — members are
         auto-added to them). The CLI surfaces all default channels and takes
         no view on which is "best" to post in; pick per your use case.
         Paginated: a full page emits {"@pagination":{next_cursor}} — pass it
         to --cursor for the next page.
GET      usergroup get <S…|@handle …> — 'get <id>...' NDJSON default: one
         record or {"@unresolved":{id,reason,fixable_by}} per input in order;
         item-level miss → exit 0. --format json → object (one id) or
         {"data":[…],"@unresolved":[…]} envelope (several).
         usergroup list/get also take --format transcript (human digest).
MEMBERS  usergroup members <S…|@handle> [--resolve none|cached|auto|fresh] [--include-disabled]
         Who is in the group: user ids (chain into 'user get'), or profiles
         with --resolve cached/auto/fresh. To answer "which groups am I in?", scan
         'usergroup list' membership (or check 'auth test' user id against
         members).`,

	"emoji": `agent-slack emoji — workspace custom emoji (:shortcode:).

Custom emoji are sent as literal :shortcode: text — Slack renders them, so no
special handling is needed in message bodies. These commands are for DISCOVERY:
which custom names exist, and what an alias resolves to. The standard unicode
set is handled separately (built in); 'emoji get' falls back to it.

LIST     emoji list [--full] [--limit 200] [--cursor …]
         NDJSON of the workspace's CUSTOM emoji, sorted by name. Lean by
         default: name plus alias_for (for aliases). --full adds the image url.
         Does NOT include the ~1.8k standard unicode emoji. Paginated (a busy
         workspace can have thousands): a full page emits
         {"@pagination":{next_cursor}} — pass it to --cursor for the next page.
GET      emoji get <name…> — :colons: optional; 'get <name>...' NDJSON default:
         one record or {"@unresolved":{id,reason,fixable_by}} per input in
         order; item-level miss → exit 0. --format json → object (one) or
         {"data":[…],"@unresolved":[…]} envelope (several). Unified lookup over
         custom then standard emoji: custom → {custom:true, url|alias_for};
         alias → followed one hop (url or unicode); a standard name → {unicode}.
         Names are matched EXACTLY (case-folded only; -_+ not collapsed).
SEARCH   emoji search <query> [--limit 20] [--cursor …] [--full]
         Fuzzy-rank CUSTOM emoji by name. Tiers (high→low score): exact, prefix,
         token_prefix (matches a -_+-delimited token, so 'parrot' finds
         'party-parrot'), contains, fuzzy (edit distance). Each row carries
         {match, score}. Unlike get, the query is folded (case + -_+ collapsed).
         Paginated: a full page emits {"@pagination":{next_cursor}} — pass it to
         --cursor for the next page.
ADD*     emoji add <name> --image <path> --yes      (png/gif/jpeg/webp)
         emoji add <name> --alias-for <other> --yes  (alias an existing emoji)
         Creates a workspace-wide custom emoji. Needs a user/browser token.
REMOVE*  emoji remove <name> --yes — delete a custom emoji.
         * destructive: without --yes returns what WOULD happen, no mutation.
CACHE    Backed by the per-workspace 'emoji' cache (24h). 'cache warm emoji'
         pre-fills it; within the window a name miss is authoritative. add and
         remove drop the cache so the next list/get reflects the change.`,

	"search": `agent-slack search — messages and files.

  search all|messages|files <query>
  Filters: --channel (repeatable; falls back to scanning channel history —
  catches messages Slack's search index misses), --user, --after/--before
  YYYY-MM-DD, --content-type any|text|image|snippet|file, --limit 20,
  --max-content-chars 4000.
  Message hits include a permalink for chaining. File hits download
  automatically and report local paths (that's the point — agents read
  them); 'search messages' accepts --download for message attachments.`,

	"workflow": `agent-slack workflow — discover and run workflows.

LIST     workflow list <channel> — bookmarked + featured workflows with
         Ft… trigger ids.
PREVIEW  workflow preview <Ft…> — metadata, no side effects.
GET      workflow get <Ft…|Wf…> — definition: form fields (name/title/
         required) + steps.
RUN      workflow run <Ft…> --channel <…>
         Without --field: trips the trigger. With --field "Title=value"
         (repeatable, case-insensitive titles): submits the workflow's form —
         requires browser auth (xoxc/xoxd) since it drives Slack's client
         APIs over a short-lived WebSocket.
         Values map to the form's input types: text/rich text/number take the
         value verbatim; drop-down and multiple choice match an option by
         label or value; tick boxes take comma-separated options; dates are
         YYYY-MM-DD. File uploads are unsupported (clear error). Slack-side
         validation failures surface as errors — submitted:true means the
         form actually cleared (response_action "clear").`,

	"later": `agent-slack later — saved-for-later (browser auth).

LIST     later list [--state in_progress|archived|completed|all]
         [--limit 20] [--counts-only] — items + {"@counts":…} meta line.
         --format transcript groups items by state (--tz/--with-ids).
MUTATE   later save|complete|archive|reopen|remove <target> [--ts …]
REMIND   later remind <target> --in <30m|2d|tomorrow 5pm|next friday>`,

	"canvas": `agent-slack canvas — canvases as Markdown.

GET  canvas get <…/docs/… URL | F…> [--max-chars 20000]
     Downloads the canvas HTML export and converts it to Markdown. JSON by
     default ({"canvas":{id,title,markdown}}); --format transcript prints the
     Markdown body directly under a "──── <title> ────" divider.`,

	"file": `agent-slack file — point pulls.

DOWNLOAD  file download <F…> — fetch one file (by the id shown in message/
          search file metadata) to the cache dir; prints the local path.
          Canvas-mode files convert to Markdown.`,

	"api": `agent-slack api — raw escape hatch.

CALL  api call <method> [--params '<json>'|<file>|-] [--multipart]
      POSTs any Slack Web API method with stored credentials and prints the
      raw response. Prefer wrapped commands when they exist. --multipart for
      internal methods (saved.*) that ignore urlencoded params.`,

	"auth": `agent-slack auth — credentials (stored in the OS keychain where available).

SETUP   auth import-desktop — extract xoxc/xoxd from Slack Desktop (best).
          Mac App Store Slack on macOS 14+: the terminal needs Full Disk
          Access (sudo won't help); the error hint says so.
        auth import-browser <name> — chrome, brave, firefox, zen, opera, safari
        auth parse-curl — paste a copied 'Copy as cURL' Slack request (stdin)
        auth add [--alias <alias>] --workspace-url <url>
          (--token xoxb…|--xoxc … --xoxd …)
        auth add --workspace-url <url> --form — native OS dialog prompts the
          human for the secret; use this so tokens never appear in chat.
        auth add --workspace-url <url> --stdin — read secrets as one JSON
          object on stdin ({"token": …} or {"xoxc": …, "xoxd": …}); the
          machine path (scripts, enrollment) — nothing in argv or env.
ALIAS   every credential set has a unique alias (derived from the workspace
          when omitted). Several aliases may hold the same workspace URL —
          e.g. two humans in one Slack. Imports update the entry whose URL
          they match; if several share it, re-run auth add with --alias.
VERIFY  auth list (ls) — aliases + where each secret is stored; flags
          secrets whose Keychain entry is gone. No secret material printed.
        auth test — calls Slack's auth.test with the resolved credentials.
MANAGE  auth set-default <alias> | auth remove <alias> (also clears that
          workspace's identity cache + downloads; both accept any
          --workspace selector)
ENV     SLACK_TOKEN (+ SLACK_COOKIE_D + SLACK_WORKSPACE_URL for xoxc browser
          tokens) override the stored credentials for one invocation.
        AGENT_SLACK_REQUIRE_IDENTITY=1 — fail closed: refuse any invocation
          without an explicit --workspace (no default/env fallback). Set by
          multi-user MCP runners so a missing identity binding errors loudly
          instead of acting as the wrong user.
MCP     a named principal minted without --bind (mcp pair add <name>)
          self-enrolls in the browser during the OAuth approval: their pasted
          token is verified via auth.test and stored under alias = principal.
NOTE    expired browser tokens auto-refresh from Slack Desktop mid-command.`,

	"unreads": `agent-slack unreads — unread messages across channels, DMs, threads.

  unreads [--counts-only] [--max-messages 10] [--max-body-chars 4000] [--include-system]
  One sweep of everything unread. --counts-only returns just per-conversation
  counts (no bodies) — cheapest triage. --max-messages caps messages shown per
  conversation; --max-body-chars truncates each body (-1 = unlimited).
  --include-system keeps join/leave/topic system messages (dropped by default).
  --format transcript renders a per-channel digest (--tz/--with-ids).`,

	"cache": `agent-slack cache — inspect, pre-fill, and clear the resolution cache.

Awkward resolutions (channel name→ID, @handle→ID, profiles, workflow metadata,
custom emoji) are cached per identity under
~/.cache/app.paulie.agent-slack/<team_id>/<user_id>/ (downloads + emoji images
nest there too). The team_id/user_id are resolved once from auth.test and stored
in credentials.json, so re-auth as a different user gets a clean namespace.
Never message bodies. Transparent — it fills as you work; reach for these only
when you want to control it.

INFO   cache info — what's cached per identity (entries, bytes, age).
WARM   cache warm [users|channels|usergroups|emoji|dm-channels] [--page-delay 1s] [--no-bots] [--stale-only]
       Pre-fetch list endpoints (all categories if none named) so resolution and
       completions are instant and offline, and --resolve auto is free. Paginates
       each, paced for rate limits, streams JSONL progress (filter done:true for
       the per-category summary). dm-channels caches open-DM ids from the existing
       DM list (never opens a new DM); it also fills free during a users warm.
       Arms a completeness sentinel: within
       cache.ttl.*-complete (30m) a later miss is authoritative (no remote
       lookup). --no-bots excludes bots (leaves the user set incomplete, sentinel
       un-armed). --stale-only re-warms only categories whose sentinel lapsed.
PURGE  cache purge [--workspace <sel>] [--all-workspaces] [--downloads]
       Delete cached data (local + regenerable): the resolution cache for one
       workspace's identity by default, or all identities (also sweeps any
       pre-identity-layout orphans). --downloads also clears downloaded files
       (kept by a plain purge) at the same scope — one identity, or every
       identity with --all-workspaces. 'auth remove <url>' clears a workspace's
       whole identity cache subtree.
TUNE   per-invocation --no-cache / --refresh-cache / --cache-ttl <dur>; persist
       via 'config set cache.ttl.<category>' or AGENT_SLACK_CACHE_TTL[_<CAT>].`,

	"config": `agent-slack config — persistent settings in config.json.

  config get <key> | set <key> <value> | list | unset <key>
  Precedence: flag > env > config > built-in default.
  Settable keys are cache TTLs: cache.ttl.{users, channels, channel-names,
  handles, workflow-list, workflow-preview, workflow-schema} plus the serve
  windows cache.ttl.{get, list}. Values are Go durations (30m, 2h, 24h; 0
  disables reads for that category). Example: config set cache.ttl.channels 30m.
  ('config list' prints the full key set; other TTLs use the per-invocation
  --cache-ttl / AGENT_SLACK_CACHE_TTL overrides.)`,
}
