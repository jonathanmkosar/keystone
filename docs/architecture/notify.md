# Notices on the phone

Folders: `internal/notify`, `internal/notify/apnstest`; the hooks in `internal/turn/notify.go`, `internal/jobs` and `internal/research`; the command in `tools/tenant/notify.go`; the check in `tools/verify/notices.go`.

Keystone sends a short notice to a person's iPhone through Apple's push service (APNs) when something wants them while the Keystone app is not open on that chat (P22-04, decision [1077](decisions/1077-notices-go-through-apples-push-service-to-the-iphone-app-first.md)): a card that waits for their answer, a reply that finished, a scheduled task, background task or research that finished. The iPhone app asks for permission, adds its phone with the routes below, says when it goes to the background and comes back, and opens the chat a notice names when it is tapped.

Provisional: built and proven against a stand-in for Apple's service on this machine (`apnstest`), with a key made in the tests. Nothing reaches a real phone until the owner has a paid Apple Developer account and stores its APNs key (`tools/tenant notify key`, [runbook](../runbooks/notices.md)). The app's half is built in its own repo.

## What happens

```mermaid
flowchart TD
    E[A card waits / a person's reply ends / a task or research delivers its result] --> A{notify.on, and the kind in notify.kinds?}
    A -- no --> X[nothing]
    A -- yes --> B{A reply quicker than notify.after?}
    B -- yes --> X
    B -- no --> C{A screen reads the turn's stream, or a phone's app says it is open on the chat?}
    C -- yes --> X
    C -- no --> D{Any phone added?}
    D -- no --> X
    D -- yes --> Q{In notify.quiet_hours?}
    Q -- yes, and not a card with notify.cards_in_quiet --> H[held: one per chat, sent when the hours end]
    Q -- no --> G{The chat sent one within notify.gap?}
    G -- yes --> X
    G -- no --> K{The install has its APNs key?}
    K -- no --> X
    K -- yes --> S[one notice to each phone, in the background]
    S --> AU[two audit entries for each: kind and device, then outcome]
    S --> R{Apple answers}
    R -- 200 --> OK[sent]
    R -- 410, BadDeviceToken, Unregistered, DeviceTokenNotForTopic --> RM[the phone's row is removed]
    R -- 403 ExpiredProviderToken --> RN[a new token, and once more]
```

The decision is made at once, as the event happens, from the person's own database; only the send waits on Apple, in a goroutine of its own that opens the person's store again. A turn never waits for a notice.

### The events

| Kind | Where it is told | Who |
| --- | --- | --- |
| `approval` | `turn.Runner.approveStep`, when a step's cards are asked and the step starts to wait | any turn: a chat's, a task's round, a sub-agent's; the notice opens the chat the card is in |
| `reply` | `turn.Runner.runTurn`, after a turn ends as done | only a turn the person sent themselves through a route (`turns.sent_by` is `person`): a task's rounds run as the person but are not sent by them; `Took` is from their message to the end |
| `job` | `jobs.Runner.deliver` and `deliverInPlace`, and `research.Runner.deliver`, once the result or the note is in the chat | a scheduled run, a background task, a research task; the notice opens the chat the result is in |

`Watched` is true when a stream of the turn is being read at that moment (`turn.Runner.readers`): a page or the app is on the chat. The reply's is read before the end event is written, so a page that leaves as the turn ends still counts.

### Open screens

A notice goes only when no screen of the person's has the chat open. Two things say a screen has it (decision [1078](decisions/1078-a-screen-has-a-chat-open-when-it-reads-the-turn-or-the-app-says-so.md)):

- **A stream of the turn is read**, by the web page or the app. This needs nothing new from either.
- **The app says so**: `PUT /api/v1/me/devices/{id}/state` with `open` and the chat on screen, as it comes to the front, every minute while it stays there, and `open: false` as it goes to the background. The word holds for `notify.open_for` (90s), so an app killed without a word is taken as away soon after.

A phone whose app is at the front on another chat still gets the notice; the app decides how to show it.

### What a notice says

The title is the kind's words, `notify.Words`: "Keystone needs your answer", "Your reply is ready", "Your task is done", and for the test, "Notices from Keystone are on". The body is the chat's title when `notify.titles` is on, the chat has one, and the chat may show it (decision [1082](decisions/1082-a-notice-carries-the-chats-id-and-at-most-its-title.md)):

- A chat **held for sensitive content** (`recall.Held`: it was sent content from a sensitive space) never sends its title. Apple's service carries the notice, and a lock screen shows it; fixed rule 3 is about models, and this follows its spirit.
- An **incognito** chat never sends its title either.

Nothing else of the chat goes: no words of a message, no tool, no model. The chat's id goes so a tap opens it.

### The send

`internal/notify/apns.go`. An HTTP/2-only client (`http.Protocols` with HTTP/2 alone, TLS 1.2 or later, no proxy from the environment, no redirect). The address is made from one of two constants, `api.push.apple.com` for a phone built for `production` (App Store, TestFlight) and `api.sandbox.push.apple.com` for `development` (a build from Xcode), and a request whose host is anything else is refused before it is made (decision [1081](decisions/1081-the-sender-names-apples-two-hosts-alone-and-a-stand-in-is-reached-by-the-connection.md)).

The provider token is an ES256 JWT, header `{"alg":"ES256","kid":<key id>}`, claims `{"iss":<team id>,"iat":<now>}`, signed with the install's `.p8` key. One token is kept and made again when it is 50 minutes old (Apple refuses one older than an hour), when the key changes, and once when Apple answers `403 ExpiredProviderToken`.

Headers: `authorization: bearer <token>`, `apns-topic: <the phone's bundle id>`, `apns-push-type: alert`, `apns-priority: 10`, `apns-expiration` a day ahead, and `apns-collapse-id: keystone-<chat id>`, so a later notice of a chat replaces the one before on the phone.

### The key

Three secrets in the install vault, `data/admin/secrets.bin`: `notify.apns_key` (the `.p8` file's text), `notify.apns_key_id` and `notify.apns_team_id` (decision [1079](decisions/1079-the-apns-key-is-the-installs-and-the-bundle-id-is-the-phones.md)). `tools/tenant notify key <path-to-.p8> <key-id> <team-id>` checks the file is an ECDSA P-256 key in PKCS#8 and the ids are ten capitals and digits, and keeps them. A running server reads the vault at each notice, so a stored key works from the next one with no restart. `notify key --check [<bundle-id>]` signs a token and sends a silent push to a device token of zeros at Apple's sandbox: `403` says the key was refused, `400 BadDeviceToken` (or `MissingTopic`) says it was taken and nothing was sent. `notify status` says whether there is one. Nothing prints the key.

### Quiet hours

`notify.quiet_hours` is two times of day in the person's time zone (`agents.time_zone`, else the machine's), such as `21:00-07:00`; it may run over midnight. In those hours a reply or a task is **held**: a row in `notify_held`, one for each chat, and a timer for the hours' end (decision [1080](decisions/1080-quiet-hours-hold-one-notice-for-each-chat-until-they-end.md)). At the end each held chat sends one notice, by the rules as they stand then. A waiting card goes at once when `notify.cards_in_quiet` is on, as it ships: work is held until the person answers. The timer is in memory; after a restart, the held rows go with the person's next event outside quiet hours.

### The audit log

Each send is two entries in the person's audit log, kind `tool`, actor `notify`, action `apns_send`: one `started` with `{"kind","device","environment"}`, and one `ok`, `refused` or `error` with `{"status","reason","outcome"}`, where outcome is `sent`, `refused`, `gone` or `failed`. Never the words, the device token or the key; the token is also passed to `audit.Append` to be scrubbed. The server's log says why a notice was not sent, in words of the rule, never what it would have said.

## Storage

`internal/tenant/migrations/20261220T210000_notify_devices.sql`, in each person's own database:

- `notify_devices`: one row for each phone: `token` (unique), `platform` (`ios`), `environment`, `topic` (the bundle id), `name`, `address` (the Keystone address it added itself from, the `Host` it called), `app_open`, `open_chat`, `seen_at`, `last_sent_at`, `last_outcome`.
- `notify_chats`: when each chat last sent a notice, for `notify.gap`. It goes with its chat.
- `notify_held`: one held notice for each chat. It goes with its chat.

## Settings

In `settings/notify.json`.

| Setting | Scope | Default | What |
| --- | --- | --- | --- |
| `notify.on` | person | true | whether notices go at all |
| `notify.kinds` | person | `approval,reply,job,brief,today` | the events that send one |
| `notify.after` | person | 30s | a reply quicker than this sends none |
| `notify.gap` | person | 2m | at most one notice for each chat in this time |
| `notify.quiet_hours` | person | empty | two times of day; replies and tasks wait for their end |
| `notify.cards_in_quiet` | person | true | a waiting card goes in quiet hours too |
| `notify.titles` | person | true | a notice shows the chat's title (never a held or incognito chat's) |
| `notify.open_for` | install | 90s | how long the app's word that it is open holds |
| `notify.send_timeout` | install | 10s | how long one notice waits for Apple |

## The contract the iPhone app keeps

Every route needs the person's session (the `keystone_session` cookie), as every route does, and reaches that person's own phones alone; another person's phone id answers `404 not_found`.

### `POST /api/v1/me/devices`

Add the phone, or refresh its token. Call it after `registerForRemoteNotifications` gives a token, and again at each launch (the token can change).

```json
{
  "token": "<the device token in hex, as Data mapped to %02x>",
  "platform": "ios",
  "environment": "development",
  "topic": "<the app's bundle id>",
  "name": "<the phone's name, optional, at most 100 characters>",
  "replaces": "<the id of this phone's earlier row, optional, when the token changed>"
}
```

`environment` is `development` for a build from Xcode (the `aps-environment` entitlement `development`) and `production` for TestFlight and the App Store. The same token, or `replaces`, refreshes that row (`200`); otherwise a row is added (`201`). The answer is `{"device": Device, "ready": bool}`, where `ready` says the install has its key. `400 invalid` names what is wrong.

`Device` is `{"id", "platform", "environment", "topic", "name", "address", "token_end", "open", "open_chat", "created", "seen", "last_sent", "last_outcome"}`; `token_end` is the token's last six digits, and the token itself is never sent back. Keep `id`: the other routes take it.

### `GET /api/v1/me/devices`

`{"devices": [Device], "ready": bool, "on": bool}`: the person's phones, the newest first; whether the install has its key; and the person's `notify.on`. The Settings row reads this.

### `PUT /api/v1/me/devices/{id}/state`

`{"open": true, "chat_id": "<the chat on screen, or empty>"}` when the app comes to the front, when the chat on screen changes, and every 60 seconds while it stays at the front; `{"open": false}` from `sceneDidEnterBackground`. Answers `204`. Without it, a chat open on the phone is known only while a turn of it streams.

### `DELETE /api/v1/me/devices/{id}`

Takes the phone away (`204`). The app calls it when the person turns notices off in its Settings row, or signs out.

### `POST /api/v1/me/devices/{id}/test`

Sends one test notice now, whatever the person's rules, and waits for Apple: `{"outcome": {"device", "outcome", "status", "reason"}}`, where `outcome` is `sent`, `refused`, `gone` (the row was removed) or `failed`. `409 not_ready` when the install has no key yet.

### The payload

```json
{
  "aps": {
    "alert": { "title": "Your reply is ready", "body": "<the chat's title, when it may show>" },
    "sound": "default",
    "thread-id": "<chat id>",
    "interruption-level": "time-sensitive"
  },
  "keystone_kind": "reply",
  "chat_id": "<chat id>"
}
```

- `keystone_kind` is `approval`, `reply`, `job`, `brief`, `today` or `test`. `interruption-level` is `time-sensitive` on `approval` alone (the app needs the Time Sensitive Notifications capability for it to break through Focus; without it, the notice is an ordinary one).
- `chat_id` is the chat to open on a tap (`userNotificationCenter(_:didReceive:)`). It is absent on `test`. `thread-id` groups a chat's notices; the test's is `keystone-test`.
- `body` is absent when the chat has no title, is held or incognito, or `notify.titles` is off.
- A later notice of the same chat replaces the earlier one (`apns-collapse-id`).

## Proof

- `internal/notify/notify_test.go`: against the stand-in, a reply sends one notice to each phone at its environment's host over HTTP/2, with the right key, team, topic, collapse id and payload; the rules hold notices back (`notify.after`, a watched turn, an open app and its lapse, `notify.gap`, `notify.kinds`, `notify.on`); a held chat and `notify.titles` off send no title; a gone phone is removed; quiet hours hold a reply and let a card through, and send the held reply once at their end; no key sends nothing and the test route says not ready; an expired token is renewed once; the key is checked and signed, and another key is refused; only Apple's hosts are named. The audit log and the server's log hold no words, token or key.
- `tools/tenant/notify_test.go`: the command keeps the key, never prints it, and the check says whether the stand-in took it.
- `tools/verify`, the `notices` check: on the real server with the shipped settings, two invented people and the stand-in, the item's proof end to end through the routes (above), and from the source that the package names Apple's two hosts and no other address, that only the stand-in and the checks give it a `Reach`, that no log line in the package is given the key, a token or a notice's words, and that the settings ship as the item says.

Not checked here: a real phone, Apple's real hosts, and the app's half.
