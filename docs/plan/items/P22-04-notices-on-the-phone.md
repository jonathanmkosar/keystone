# P22-04. Notices on the phone

Status: provisional
Lane: core, interface (and the iPhone app's repo)
Depends on: nothing
Owner gate: A paid Apple Developer account, and from it an APNs key (a `.p8` file, its key id and the team id), stored in the install's secrets by command. Until then, everything is built and proven against a stand-in push service.
Built without the gate: The server's sender, its routes, its settings, the events that notify, and the iPhone app's request for permission and its device token, built behind a switch so the app still builds on a free team.
Scope: Keystone sends a short notice to the person's iPhone through Apple's push service (APNs) when something wants them while the app is not open: an approval card that waits, a reply that finished, a scheduled job or research that finished, and later the brief. The iPhone app asks for permission, registers its device, and opens the right chat when a notice is tapped.
Proof: Against a stand-in APNs on this machine: a device registers, a turn that ends while the device is away sends one notice of the right kind to the right device, a held chat's notice carries no title, a device the service says is gone is removed, and the audit log has each send. On the owner's phone, once the key is stored: a notice arrives on the lock screen and tapping it opens the chat.

The spec listed P22-02 before this item; that is for the brief's notices (P22-09), not for the way a notice is sent, so this item starts now.

See `docs/plan/SPEC-version-five.md` (1h) for the step this item belongs to, and decision 1077 for why Apple's push service and not web push.

## Why now

On December 20, 2026 the owner asked whether notifications were set up for the Keystone app, and said: "For notifications lets assume we are going to get developer subscription and update in anticipation". The spec planned standard web push to the web app saved to the home screen. The owner uses the iPhone app, and a paid account gives that app push, so the app comes first (decision 1077). Web push stays possible later through the same events.

## The work, in order

1. **The sender**, a new package `internal/notify`. A device row in the person's own database (token, platform, the address it registered from, when it was last seen, whether the app is open). An APNs client over HTTP/2 with token authentication: an ES256 JWT signed by the install's `.p8` key, kept in the install's secrets and never logged, renewed before its hour is out. Sends only to Apple's two hosts (`api.push.apple.com`, `api.sandbox.push.apple.com`), or to the stand-in in tests. A device Apple answers `410` or `BadDeviceToken` for is removed. Each send is in the person's audit log with its kind and outcome, never its words.
2. **The routes.** `POST /api/v1/me/devices` (register or refresh a token, with the environment the app was built for), `DELETE /api/v1/me/devices/{id}`, `GET /api/v1/me/devices`, and `POST /api/v1/me/devices/{id}/test` (one test notice). `go run ./cmd/keystone openapi`.
3. **The events.** A card that waits (`approval`), a reply that finished after `notify.after` (`reply`), a scheduled job or research that finished (`job`). A notice goes only when no screen of the person's has the chat open (the app says when it goes to the background and comes back), at most one per chat per `notify.gap`, and never in `notify.quiet_hours` except a waiting card if `notify.cards_in_quiet` says so.
4. **What a notice says.** Its kind in words ("Keystone needs your answer", "Your reply is ready") and, by `notify.titles`, the chat's title. A chat held for sensitive content never sends its title: Apple's service carries it (fixed rule 3 is about models, and this follows its spirit). The notice carries the chat's id so a tap opens it; nothing else of the chat.
5. **The install's key.** `go run ./tools/tenant notify key <path-to-.p8> <key-id> <team-id>` stores it in the install's secrets; `notify key --check` signs a JWT and asks Apple's sandbox host whether it is accepted, sending no notice. The runbook `docs/runbooks/notices.md` says where in the Apple Developer site each value comes from.
6. **The iPhone app** (its own repo). Behind a build setting `KEYSTONE_PUSH = YES` in `Local.xcconfig`, so a free team still builds: the Push Notifications capability and `aps-environment`, asking for permission the first time a reply or card would have notified (not at first launch), registering the token with the route above, telling the server when it goes to the background, and opening the chat when a notice is tapped. A row in Settings shows whether notices are on and sends a test notice.
7. **Settings** in `settings/notify.json`: `notify.on` (on), `notify.kinds` (approval, reply, job), `notify.after` (30s), `notify.gap` (2m), `notify.quiet_hours` (empty), `notify.cards_in_quiet` (on), `notify.titles` (on).
8. **Finish as every item does.** `docs/architecture/notify.md`, journal entries in both repos, this status, `STATE.md`.

## Plan

Core lane, branch `core/p22-04-notices`: steps 1 to 5, 7 and 8. Step 6, the iPhone app, is another session's, in its own repo, against the contract in `docs/architecture/notify.md`.

- `internal/notify`: the device rows (a migration in the person's own database), the APNs client (HTTP/2, an ES256 token from the install's `.p8` key in the install vault, renewed before its hour is out, Apple's two hosts only), the rules (open screens, `notify.after`, `notify.gap`, quiet hours, the held chat's title), the audit entries, and the routes under `/api/v1/me/devices`, with a state route the app calls as it goes to the background and comes back.
- Hooks in the turn runner (a waiting card, a reply that ended), the task runner and research (a result delivered), each nil when no notifier is given.
- `tools/tenant notify key` and `notify key --check`; `settings/notify.json`; the runbook; the doc; a standing check `notices` in `tools/verify`.
- Proof: against a stand-in APNs, an `httptest` HTTP/2 TLS server on this machine, with invented data only.

## Where it stands

December 20, 2026, core 039: steps 1 to 5, 7 and 8 are built on the server and proven against a stand-in for Apple's service (`internal/notify/apnstest`), in the tests and the standing check `notices`. Provisional on the owner gate: no key exists, so nothing has met Apple's real hosts or a phone. Step 6, the app, is built in its own repo against the contract in `docs/architecture/notify.md`. The app's word that it is open is `PUT /api/v1/me/devices/{id}/state` (decision 1078).

## Questions for the owner, each with the answer built until he says otherwise

- Should a notice show the chat's title? Built: yes, except a held chat, which never does.
- Should a waiting card notify in quiet hours? Built: yes; replies and jobs wait until morning.

## Stop and write it in STATE.md, do not guess

- Anything that needs the owner's Apple account, the `.p8` key, his password or keychain.
- A send to any host but Apple's two and the test stand-in.
