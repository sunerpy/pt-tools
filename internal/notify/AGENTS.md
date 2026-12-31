# `internal/notify/` — Notification Channels and Delivery

## Role

This package provides transport-neutral notifications, channel factories, fan-out, dedupe, quiet hours, digesting, and durable retry. Supported production adapters are Telegram, QQ/OneBot, the Feishu app bot (`feishu_app`, inbound and outbound), the WeCom self-built app (`wecom_app`, outbound, inbound through an HTTP callback when receiving is turned on), the WeCom AI bot (`wecom_aibot`, inbound and outbound over one long connection), generic webhook, WeCom webhook, and the outbound-only Bark, ServerChan, ntfy, DingTalk, and Feishu group-bot adapters.

## Core Interface

```go
type Channel interface {
    Type() string
    Init(context.Context, *models.NotificationConf) error
    SupportsInbound() bool
    Send(context.Context, Notification) error
    OnInbound(InboundHandler)
    Close(context.Context) error
    Healthy() bool
}
```

## Layout

```text
internal/notify/
├── channel.go / notification.go # Transport contracts and DTOs
├── registry.go                  # Channel type → factory
├── router.go                    # Enabled-config fan-out, dedupe, timeout
├── outbox.go                    # Durable retry worker
├── digest.go                    # RSS notification batching
├── quiet.go                     # Cross-midnight quiet-hour calculation
└── adapter/
    ├── telegram/                # Inbound/outbound + callback actions
    ├── qq/                      # OneBot/NapCat inbound/outbound
    ├── feishuapp/               # Feishu/Lark custom-app bot: SDK long connection in, im/v1 text out
    ├── wecomapp/                # WeCom self-built app: message/send out, encrypted callback in (web route)
    ├── wecomaibot/              # WeCom AI bot: one WebSocket long connection for callbacks, replies and pushes
    ├── webhook/                 # Stateless generic webhook
    ├── wecom/                   # WeCom webhook (sends through outbound/)
    ├── bark/ serverchan/ ntfy/  # Outbound-only push services
    ├── dingtalk/ feishu/        # Outbound-only group bots (official hosts only, optional signing)
    └── outbound/                # Shared HTTP client for the outbound-only adapters (see below)
```

## Delivery Paths

- `Router.Route` loads enabled configurations, applies an optional allow-list and 60-second dedupe, initializes/reuses channel instances, and fans out with a bounded timeout.
- At startup and on reload, publish each live reply channel before calling its `OnInbound` handler. Queued commands can need a reply as soon as the handler is registered.
- Immediate app delivery uses live channel instances. Failures are persisted to `NotificationOutbox` when an outbox is available.
- `OutboxWorker` retries due rows at bounded backoff and marks exhausted rows dead.
- RSS delivery adds a separate idempotency row in `RSSNotificationLog`, applies quota/quiet-hour policy, and may use `DigestBuffer` before sending.

## Events and Message Templates (M21)

- Every business notification carries `Notification.Event` (`event.go`): type, time and typed variables. Producers build it only with `NewEvent(type, at, fields)`; it keeps only the variables declared in the catalog (`events.go`), converts numbers by the declared kind (`int` → int64, `float` → float64, never by the JSON literal) and caps lists at 100 entries (`items_more`). `Event.UnmarshalJSON` runs the same normalization, so the outbox, `RSSNotificationLog` and `MonitorNotificationLog` retries render exactly like the live send.
- `Templates` (`templates.go`) holds the global per-event templates loaded from `models.NotificationTemplate`; `Apply` re-renders title/text and keeps the built-in text when there is no template, rendering fails, or the result is empty. It runs in `cmd`'s `liveNotifyManager.Send` and in `OutboxWorker.sendViaNewChannel`; ChatOps replies are never templated.
- `tmpl/` is the sandbox around `text/template`: no `define`/`template`/`block`, `range` only over catalog list variables, at most two levels, a static worst-case budget of 200000 steps (every node, command and argument counts, a range multiplies its body by 100; Go 1.22+ ranges over integers, so this is the only bound on iterations, and it also bounds the unmetered builtins `len`/`slice`/`and`/`or`/`not`, field and variable lookups) and at most 64 declared variables (variable lookups scan the stack), number-aware comparisons, a `printf` with widths and precisions up to 256 and no `*`/`[n]`, source and output caps, and a 64 KiB cap on every function result that can grow and on the summed arguments of the functions that concatenate them (`printf`, `print`, `println`, `html`, `js`, `urlquery`): function results feed other functions before the output cap sees them. On top of that every function charges its arguments and result to a 4 MiB budget shared by one render, so loops cannot add up; `Template.exec` binds a fresh function map with a new budget on a clone for every execution. A new function must charge the same budget. Keep these when adding functions.

- The generic `webhook` adapter renders its own request (`adapter/webhook/request.go`): method, body format (`json`/`text`/`form`/`custom`), a body template and a URL template limited to path and query (the rendered scheme and host must equal the literal prefix's). An empty body template sends the legacy JSON plus `event`. `CheckConfig` renders every event's sample, and a `json` body must be valid JSON. The editor's presets live in `web/frontend/src/utils/webhookPresets.json`; `TestWebhook_PresetsPassCheck` runs each through `CheckConfig`. Only 2xx is success; transport errors keep only the innermost layer without the URL (`reason`), because the query may carry tokens. `POST /api/chatops/webhook/preview` renders without sending.

## Stateful Adapter Warning

Do not create a second live Telegram, QQ or Feishu app listener for outbox delivery: it can collide on polling, ports, or connection ownership. Outbox retries go through the production live-channel manager (`OutboxWorker.SetLiveSender`); the factory path is only a fallback for stateless webhook adapters and decrypts `ConfigJSON` first. Changes here require explicit lifecycle tests.

The Feishu app long connection runs in cluster mode: when one app has several connections, each event goes to one of them at random, so a second client silently steals events. `feishuapp.Init` only parses the config and builds the send client; the long connection starts on the first `OnInbound` (the `checkConf` path and the outbox fallback never call it), a process-wide `app_id` registry keeps two configurations from sharing one app. The registration is released only after the supervisor and the SDK's `Start` have returned (the old connection is really gone), so a `Close` that times out keeps it until then; releasing also leaves the queued, not yet started messages in the registry, and the next instance with the same configuration ID takes them when it claims the app (waiters are woken on release; unclaimed messages are dropped after 2 minutes with a Warn). The message being processed is cancelled with the channel context, like Telegram and QQ. Inbound handling acks within the platform's 3-second limit: it dedupes by `message_id` process-wide (survives hot reload), refuses messages older than 30 minutes, and hands commands to a per-user queue ordered by the message's `create_time` (the SDK calls the handler from one goroutine per frame, so the worker waits 200 ms after the queue becomes non-empty). Clients that never connected are reused across rounds: every new `larkws.Client` leaks one SDK cache goroutine. The SDK's Debug logs (full message bodies) are dropped.

Telegram `Healthy()` follows the latest `getUpdates` result (`pollHealthTransport`): telego retries a failing long poll internally without closing the updates channel, so transport-level results are the only signal. `runInbound` restarts the long poll with backoff if the updates channel closes while the poll context is alive.

## WeCom Self-built App (`wecom_app`)

- Outbound calls `message/send` with its own `http.Client` (`proxy_url` first, then the environment proxy; not `outbound.Default()`, because the egress IP has to be in the app's Trusted IPs). The `access_token` cache is process-wide (`tokens`, keyed by API base + corp ID + agent ID + secret fingerprint, singleflight, refreshed 5 minutes early, error codes cached for 30 s); 40014/42001/41001 invalidate and retry once. Errors never carry the request URL (secret and token are in the query) and `errmsg` passes `outbound.Clean`; 60020 names the source IP WeCom saw.
- Recipients: `Targets["chat_id"]` → `UserID` → `to_user`/`to_party`/`to_tag`. `app.withRecipient` leaves the notification alone when the channel has defaults (filling `chat_id` would drop departments and tags). Text and markdown are split at 2048 bytes (UTF-8 safe, at line breaks, 8 parts max); `<a` and `](` are neutralized; a process-wide limiter keeps under WeCom's 30/min and 1000/h per member (excess is silently dropped by WeCom): one bucket per listed UserID (lower-cased), all of a send's buckets are taken together or not at all, and departments/tags/`@all` share one bucket per group. Business notifications (with an `Event`, not `test`) set `enable_duplicate_check` for 600 s so outbox retries of a half-sent split do not duplicate; replies and tests do not.
- Inbound is the only route in pt-tools without a session: `/api/notify/wecom/callback/{key}` (`web/api_wecom_callback.go` → `ServeCallback`). `PrepareConfig` (`notify.ConfigPreparer`, run by `NotificationService` before `CheckConfig`) generates the 256-bit key when receiving is turned on and ignores keys sent by clients; `regenerate_callback: true` (the detail page's 「重新生成」 button, also accepted from the config gateway) makes it generate a new key and is never stored, and a successful save revokes the old callback before returning. A reloading instance rechecks its stored configuration before registration. The key lives in the encrypted `ConfigJSON` and is masked by `logPath`. Order: per-IP limit → constant-time key lookup (unknown key, disabled channel, receiving off → 404) → per-instance limit → timestamp within 5 minutes → constant-time SHA1 signature → 64 KiB body → strict AES-256-CBC decrypt (32-byte PKCS#7, length field, receiveid == corp ID) → corp ID/agent ID match → 10-minute replay table (`MsgId`, else nonce + timestamp). Every validation failure is 403 without a reason; only `Init` + `OnInbound` registers the key (the `checkConf` path and the outbox fallback never receive).
- Accepted text messages are answered 200 at once and queued per conf ID, corp, agent and user in the process-wide `inbox`; the worker hands each one to the live instance with the same conf ID and corp/agent (`receivers.live`), so queued messages survive hot reload; `handle` rechecks the sender against that instance's lists (like `feishuapp`), so a member removed by the reload is not served; the one in progress is cancelled with the old instance's context, and messages nobody takes within 2 minutes are dropped with a Warn. Events and non-text messages are ignored; users outside `admin_users`/`allowed_users` (lower-cased UserIDs) get a throttled reply with their UserID. Logs carry conf ID, user and msg ID, never content, echostr, keys or the random path segment. Tests use the official 90968 vector (`crypto_test.go`).

## WeCom AI Bot (`wecom_aibot`)

- Protocol: the long-connection doc (`/document/path/101463`, 2026-10-10): `wss://openws.work.weixin.qq.com`, `aibot_subscribe` with `bot_id` + `secret`, `ping` every 30 s, callbacks `aibot_msg_callback` / `aibot_event_callback`, replies `aibot_respond_msg` with the callback's `req_id`, pushes `aibot_send_msg` (markdown only). Acks have no `cmd` and are matched by `req_id` (`link.go`); this and the `<cmd>_<ms>_<hex>` request IDs follow the official Node.js SDK (`WecomTeam/aibot-node-sdk`). No public address and no trusted IP are needed.
- One connection per BotID: `bots` (`state.go`) is claimed before dialing and released by the supervisor only after the socket is closed and the read goroutine has exited, so a hot-reloaded instance waits for the old connection (`TestHotReloadNeverTwoConnections` runs against a fake server that kicks like WeCom). Another conf ID with the same BotID is a conflict (unhealthy, retries when released). `Init` only parses; the first `OnInbound` starts the supervisor. Instances that only `Init` (save-time check, outbox fallback) send through the owner's live link when the secret fingerprint matches.
- `disconnected_event` (another client subscribed with the same bot) stops reconnecting, like the SDK: reconnecting would kick the other side back. Re-saving the channel reconnects. Subscribe errors back off from 1 to 10 minutes (the doc warns about subscribe frequency); other drops back off 2 s → 2 min. The read deadline (two heartbeats + 15 s) detects dead links.
- Inbound runs in the read goroutine and must never block: dedupe by BotID + `msgid` (30 min), ignore `compat_info` callbacks, record the conversation, then queue per conf + BotID + chat + user in the process-wide `inbox` (hot-reload handoff, 2 minutes, same as `wecom_app`; a queued message goes only to an instance whose link has subscribed, `bots.live`, so its reply can be sent, and `handle` rechecks the sender against the receiving instance's lists). `text`, the text items of `mixed` and `voice.content` (WeCom's transcription, single chats only; an empty one gets a "did not catch that" reply) go to `MessageChain` with `MessageID` = the callback `req_id`; other types get a "text and voice only" reply; users outside `admin_users`/`allowed_users` (exact match, case kept: from.userid may be encrypted) get one reply with their UserID per 10 minutes in single chats, none in groups. Group text drops the leading `@name`. `enter_chat` events (first time a day in a single chat) from listed users get one text `aibot_respond_welcome_msg` with the event's `req_id` (doc: within 5 s; deduped by `msgid`, skipped when older than a minute, failures only logged); other events are ignored. Replies are written in background goroutines, never from the read goroutine (the ack arrives on the same goroutine).
- Outbound: a reply (`OriginalMessageID` is a `req_id` seen within 24 h for the same conversation) is a finished stream message via `aibot_respond_msg`; an errcode falls back to `aibot_send_msg`. Everything else is a push, allowed only to conversations that have messaged the bot (`chats.go`, persisted per bot in `app_meta` through `SetChatStore`, wired in `cmd/web.go`; changes stay dirty until a write succeeds, so a failed write or a load failure is written on the next message); unknown conversations fail with the reason, no frame is sent. Content is markdown split at 20480 bytes; `<tag` and `](` are neutralized (a `<think>` in a torrent title would hide text). A per-conversation limiter (15/min, burst 10) keeps under WeCom's 30/min and 1000/h for replies and pushes together.
- Tests run against `httptest` + `websocket.Upgrader` (`helpers_test.go`), including an HTTP CONNECT proxy for `wss`. The `qa` build reads `PT_TOOLS_QA_WECOM_AIBOT_WS_URL`.

## Outbound-only Adapters

Bark, ServerChan, ntfy, DingTalk, Feishu and WeCom send through `outbound.Client.PostJSON`:

- The request is bound to the caller's `ctx`: a timed-out send is canceled, so it cannot arrive late and then be delivered again by the outbox.
- No environment proxy, no redirects (a 3xx is a failure), responses capped at 64 KiB.
- Every connection is checked after DNS (`net.Dialer.Control`): link-local (including `169.254.169.254`), multicast and reserved addresses are never dialed; loopback and private ranges only when the request sets `AllowPrivate` (the user's `allow_private` switch on Bark/ntfy). DingTalk and Feishu webhooks must be the official HTTPS hosts.
- HTTP errors carry only the status code. Adapters pick whitelisted fields (`code`/`message`, `errcode`/`errmsg`) and pass them through `outbound.Clean` with the configured secrets. Success needs the explicit success field (Bark `code==200`, ServerChan `code==0`, DingTalk/WeCom `errcode==0`, Feishu `code==0` or legacy `StatusCode==0`, ntfy a message `id`); a missing field is a failure.
- They implement `notify.ConfigChecker`; `NotificationService` calls it with the merged plaintext config before create/update, so a bad config is rejected with `ErrInvalidConf` (HTTP 400) instead of failing at hot reload.
- Tests point official hosts at a local TLS server with `outbound.NewClient(outbound.Options{Divert: addr})`. The `qa` build reads the same divert from `PT_TOOLS_QA_NOTIFY_DIVERT`; release builds have no such switch.

## Adding an Adapter

1. Implement the full `Channel` interface under `adapter/<type>`.
2. Parse and validate only that adapter's decrypted `ConfigJSON` during `Init`; implement `ConfigChecker` when that validation needs no I/O.
3. Register a factory with `notify.RegisterChannel`.
4. Add the production side-effect import in `cmd/root.go` or `cmd/web.go`.
5. Test init failure, outbound success/error, health, inbound callback (if supported), and bounded `Close`.
6. Preserve the disclosure boundary: list DTOs redact config; only the authenticated detail editor may receive decrypted configuration. Never log it.

## Security and Reliability

- Persist adapter configuration encrypted; decrypt only in trusted wiring/service paths.
- Sanitize errors before storing/logging so tokens and signed URLs do not leak.
- Treat `Send` acceptance separately from end-user delivery when the transport is asynchronous.
- Router dedupe is an optimization, not durable idempotency; durable workflows need a DB key.
- Respect caller contexts. `Close` must not hang shutdown.
- Quiet-hour ranges support crossing midnight; use package helpers rather than custom comparisons.
