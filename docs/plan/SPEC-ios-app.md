# Plan: Keystone for iPhone

The brief is `docs/briefs/phone-app.md`. Read it first: what is in the first version, what is out, and why. This plan says how to build it, in what order, and how each step is proven. It is written to be handed to a Claude Code session on the Mac mini, which builds the app in its own repo. A few steps are server work in this repo on the Windows machine, and a few are the owner's own; each step says where it runs.

When the plan and the brief disagree, the brief wins; fix the plan.

## Where the work happens

| Place | What | Repo |
|---|---|---|
| Mac mini | The iPhone app: SwiftUI, tests, builds, install to the phone | `jonathanmkosar/keystone-ios`, private, new |
| Mac mini | Reading only: the API contract, the design, the web app as the reference for each screen | `jonathanmkosar/keystone`, branch `ios` (`reboot` plus this plan and the brief), cloned read-only |
| Windows machine | The Keystone server (released with `tools/windows/release-keystone.ps1` on `127.0.0.1:9080`), any server change the app needs, the tunnel | `jonathanmkosar/keystone`, branch `reboot` |
| The owner | Apple ID in Xcode, the phone's Developer Mode, Cloudflare dashboard, Keystone's own settings for Access | none |

The Mac mini session never changes the Keystone repo. When the app needs something the server lacks, it writes the request in `keystone-ios/docs/SERVER-ASKS.md` with what it needs, why, and the smallest change that would do, and stops on that part. The owner carries it to a Windows session, which builds it under Keystone's own loop (`AGENTS.md`, `verify`, a decision record).

## Can it go on the phone without the Developer Program?

Yes. Xcode signs an app with a free Apple ID ("Personal Team") and installs it on a phone plugged into the Mac. What a free account cannot do, and what that means here:

| Free account | Here |
|---|---|
| The app stops opening after 7 days | Plug the phone in and press Run again. Nothing is lost: the app keeps nothing of its own. |
| At most three such apps on the phone | Keystone is one. |
| No push notifications | Out of the first version anyway. |
| No Associated Domains, so no passkeys bound to the site and no universal links | Sign-in is the password at home and Cloudflare Access away. Passkeys wait. |
| No TestFlight, no App Store | Out of scope. |

So the owner joins when one of those starts to matter. No code changes when he does: the team in Xcode changes, and the capabilities above can be switched on.

## Shape of the app

- **Swift 6, SwiftUI, no third-party packages.** Keystone keeps to the standard library where it can; the app keeps to Apple's frameworks (Foundation, SwiftUI, WebKit, Speech, PhotosUI, AuthenticationServices). A package needs a reason written in a decision record in `keystone-ios/docs/decisions/`.
- **Two parts.**
  - `KeystoneKit`, a Swift package in the repo: the API client, the event-stream reader, the data types, the settings, the design tokens. No UI. Tested with `swift test`, which runs without a simulator.
  - `Keystone`, the app target: the SwiftUI screens and the web pages in the app. Tested with `xcodebuild test` on a simulator, plus UI tests for the main paths.
- **Plain functions and data** over class hierarchies, as in Keystone. Views read state from a few `@Observable` models (session, chat list, open chat); everything that can be a pure function (parsing, formatting, folding events into a message) is one, and is tested.
- **The server is the source of truth.** The app caches nothing that matters. After a restart it asks the server again.
- **Lowest iOS version** is the owner's iPhone's major version, recorded in `settings/app.json` and the Xcode project. Ask him in step 0.

### Settings

Values someone might change are in `keystone-ios/settings/app.json`, bundled, each with a title and a one-line description like Keystone's registry, read through one function in `KeystoneKit`. At least:

| Key | Default | Meaning |
|---|---|---|
| `server.away_address` | `https://ios.keystone.thekosars.com` | Keystone through the tunnel. |
| `server.home_address` | empty | Keystone on the home network, such as `http://192.168.x.x:9080`; empty uses the away address everywhere. The owner types it on the sign-in screen; it is kept on the phone, never committed. |
| `server.request_timeout` | 30s | A plain request. |
| `stream.reconnect_after` | 2s | Wait before reconnecting a dropped stream, doubling to `stream.reconnect_max`. |
| `stream.reconnect_max` | 30s | |
| `ios.minimum` | the phone's | Lowest iOS version. |

Addresses typed by the owner live in `UserDefaults`; the session cookie lives where URLSession keeps cookies; an Access token, if one is kept, in the Keychain. Nothing personal is in the repo.

### The design

The look is decided and does not change here. Sources, in the Keystone repo:

- `design/README.md`: the mark, every colour and what each is for.
- `design/tokens-draft.json`: both themes as data. Copy it into `keystone-ios/design/tokens.json` with the Keystone commit it came from noted in `design/SOURCE.md`, and generate `KeystoneKit/Tokens.swift` from it with a small script in `tools/`, so a colour is changed in one file. Dark is the lead theme; follow the phone's light or dark setting, as the web app's System choice does.
- `design/mark/`: the mark as SVG. The app icon is made from `keystone-mark-tile.svg` at every size Xcode asks for.
- `design/screens/`: mockups as markup, the reference for spacing and type. Screens marked as drafts are provisional.
- The web app's phone layouts (`web/app/src`, widths up to 760px) are how each screen behaves: the floating round controls in the chat header, the slim composer that grows, the + sheet, the model sheet with Thinking under the models, rows 44 points high, nothing taking focus by itself. Run it in a narrow browser to see it. When the web app and a mockup disagree, follow what the owner approved last, as recorded in Keystone's `docs/plan/STATE.md`, and note the choice.

Use the system font unless `design/README.md` names one. Every target is at least 44 by 44 points. Dynamic Type works on every native screen.

## The API as the app uses it

The contract is `docs/api/openapi.json` in the Keystone repo; how it behaves is `docs/architecture/api.md`, `signin.md` and `access.md`. Do not generate a client from the document: write the calls the app uses by hand in `KeystoneKit`, each with a test, and check them against the document in a test that reads a copy of it (`keystone-ios/contract/openapi.json`, copied with its commit noted).

What matters for a native client:

- **The session is a cookie**, `keystone_session`, `HttpOnly`, `SameSite=Strict`, path `/api/`, set by `POST /api/v1/session` (tenant id and password) or by `POST /api/v1/session/access`. There is no `Authorization` header today, by design. URLSession's cookie storage should carry it; step 1 proves it does, `SameSite=Strict` included.
- **Writes from a browser page on another site are refused** with 403 `cross_origin` (Go's `http.CrossOriginProtection`). A native request carries no `Origin` or `Sec-Fetch-Site` header and is let through. A web page inside the app is Keystone's own origin, so it is let through too.
- **Who can sign in**: `GET /api/v1/signin/people`, a door route.
- **Streaming** is server-sent events over a plain GET or POST: `event`, `id`, `data` lines, JSON data on one line, `: beat` heartbeats every 15 seconds, and `Last-Event-ID` to resume. The web app's reader is `web/app/src/sse.ts` (81 lines); port its rules, including a CR at a chunk's end waiting for its LF. `GET /api/v1/stream/test` is a counting stream for proving the reader.
- **A send** answers with the turn's id in `X-Turn-Id` as soon as it opens. Read `web/app/src/api.ts` for the send, the turn events, uploads, cards and models: it is the working client, and the native one should make the same calls in the same order.
- **Errors** are `{"error", "code", "request_id"}`. Show `error` to the person; branch on `code`; log `request_id`.

## Steps

Each step ends green on the app's own check (step 0 makes it) and with a short journal entry in `keystone-ios/docs/journal/`, named by date and number, saying what was built, what was proven and how, and what is provisional. Commit after each step, authored as the owner, with no agent attribution, and push the private repo.

### 0. Set up the Mac mini and the repo (Mac mini, with the owner)

The owner:

1. Installs the current Xcode from the App Store on the Mac mini and opens it once to finish its setup, including an iOS simulator.
2. In Xcode, Settings, Accounts: adds his Apple ID. It shows as a Personal Team.
3. On the iPhone: Settings, Privacy and Security, Developer Mode, on (it appears after the phone has been plugged into the Mac once with Xcode open). Restart when asked.
4. Says the iPhone's iOS version.
5. Signs `gh` in on the Mac mini (`gh auth login`), if it is not already.

The session:

1. Checks `xcodebuild -version`, `swift --version`, `gh auth status`.
2. Clones `jonathanmkosar/keystone` at `ios`, read-only, beside the new repo. `git pull` it before each step: the owner may move `ios` up to a newer `reboot`.
3. Creates `jonathanmkosar/keystone-ios` as a **private** repo with `gh repo create --private` (the owner approved the name and that it is private on December 4, 2026).
4. Writes the repo's `AGENTS.md`: what the app is, a pointer to this plan and the brief, and Keystone's rules that carry over: no agent attribution in commits; invented data only in tests and fixtures; no keys, tokens, passwords, signing certificates, provisioning profiles or Apple team IDs committed (the Xcode project uses automatic signing and the team is set locally, with `DEVELOPMENT_TEAM` kept out of the committed project, for example in an ignored `Local.xcconfig`); values that change are settings; never weaken a check to get green.
5. Writes `tools/check.sh`, the app's gate: `swift test` for `KeystoneKit`; `xcodebuild test` on a named simulator; a scan of tracked files for anything shaped like a token or key, for a `DEVELOPMENT_TEAM` value, `.mobileprovision`, `.p12` or `.cer` files, and for agent attribution in the last commit. It exits non-zero on any failure.
6. Makes the empty app: one SwiftUI screen with the mark on the page colour, the icon set, the Xcode project with `KeystoneKit` as a local package. Runs it in the simulator, then on the plugged-in iPhone with the Personal Team.

Done when: the app with the Keystone icon opens on the owner's iPhone, `tools/check.sh` is green, and the private repo has its first commit.

### 1. Prove the app can talk to Keystone (Mac mini; Keystone on Windows)

A spike on the home network, before any screen is built, because its answer can change the server.

1. Keystone runs on the Windows machine on `127.0.0.1:9080`, which the Mac mini cannot reach. The owner (or a Windows session) starts it on the home network address for the test, or runs a second instance for testing, as the release script allows. Use the **test tenant** (`test_tenant.load` is on today) and never the owner's own data for tests.
2. App Transport Security: plain HTTP on the home network needs `NSAllowsLocalNetworking` in `Info.plist`, which the App Store accepts. Add `NSLocalNetworkUsageDescription`; iOS asks the person once.
3. From a test in the app (not `swift test`, which does not share the app's cookie storage with a real device), with URLSession:
   - `GET /api/v1/signin/people`, then `POST /api/v1/session`, then `GET /api/v1/session` answers who is signed in: the cookie was kept and sent back.
   - `GET /api/v1/stream/test` arrives event by event, not all at the end, and resumes from `Last-Event-ID` after the connection is cut.
   - A `POST` that writes is not refused as `cross_origin`.
   - The same cookie, copied into a `WKWebView`'s cookie store, opens `/settings` signed in.
4. Write what happened in the journal.

If the cookie is not sent back (for example `SameSite=Strict` treated as cross-site with no main document), do not work around it in the app. Write the ask in `docs/SERVER-ASKS.md`: the smallest fix is likely for URLSession requests to set `mainDocumentURL` to the server's address; if that is not enough, a native client presenting the session in a header, which in Keystone is a change to decision 0004 and `api.md`'s "no second way to present a session" and needs its own decision record and the owner's yes.

Done when: the four checks pass against the test tenant, or the ask is written and the owner has it.

### 2. KeystoneKit: client, stream reader, types (Mac mini)

1. `Settings`: reads `settings/app.json`, falls back to each default, refuses an unknown key. Tested.
2. `EventParser` and `readEvents`: a port of `sse.ts`, tested with the same cases plus chunks split in every place, a CRLF split across chunks, heartbeats, multi-line data and a `\0` in an id.
3. `KeystoneClient`: one function per route the first version uses, found by reading `web/app/src/api.ts` for sign-in, the session, people, the chat list (Pinned, Projects, Recents), one chat, sending a message and reading its turn, stopping a turn, uploads, models and thinking levels, and answering approval and sign-in cards. Each returns typed data or a typed error carrying `code` and `request_id`. Tested against a stand-in served by a `URLProtocol` stub, with responses copied from the OpenAPI document's shapes and invented data only.
4. A contract test: every path and method the client calls is in `contract/openapi.json`.
5. `Tokens.swift` generated from `design/tokens.json`, and a test that it matches.

Done when: `swift test` covers each of the above and is green.

### 3. Sign-in and the server address (Mac mini)

1. A first screen in the approved sign-in look (Keystone's sign-in page is the reference: the arch on the card, the wordmark, the double copper rule; see interface 032 in Keystone's STATE.md for what is still open about it): the people from `signin/people` as rounds with initials, a password field, Sign in.
2. Below it, folded, "Server": the home address, which the owner types once. The app tries the home address first when one is set, and the away address otherwise or when home does not answer within a short timeout, which is a setting.
3. `wait` (429) shows its `Retry-After` in words; `refused` says the password was not right and nothing more.
4. Sign out from the side menu's foot calls `DELETE /api/v1/session` and clears cookies.
5. Away from home, the Cloudflare Access path comes in step 10.

Done when: in the simulator and on the phone, at home, the owner (as the test tenant first) signs in, closes the app, opens it again and is still signed in; sign out works; a wrong password and the wait read right.

### 4. The side menu (Mac mini)

As the web app's P10-14: Pinned (projects, then chats, folding), Projects, Recents up to the server's limit then View all, a kind icon and an unread or running dot on each row, a row menu on long press (Pin, Rename, Archive, Delete; Share and Move may open the web page), the foot with the first-name initial (opens Settings, step 9) and a New chat pill. Opens from the chat's round menu button and by swiping from the left edge.

Done when: with the test tenant's chats the menu matches the web app's phone menu side by side, and each row action does what the web app's does, checked by a UI test and by eye.

### 5. A chat, streaming (Mac mini)

1. The chat screen as P10-07: round controls floating over the chat (menu, the title pill with the project under it, a working pill, the chat menu).
2. Messages: the person's and Keystone's, Markdown rendered (headings, lists, links, code blocks with a copy button, tables as far as SwiftUI can), images, sources folded as the web app folds them, tool steps as the web app shows them. Visuals that need the web app's sandbox (charts, Mermaid, React artifacts) open as a web page in the app for now.
3. A reply streams in as it is written, the turn's events folded into the message by a pure function with tests. The chat follows the reply unless the person's finger is on it (as interface 025 on the web).
4. A dropped stream reconnects with `Last-Event-ID` after `stream.reconnect_after`, doubling to `stream.reconnect_max`; coming back to the app reconnects.
5. Stop a turn.

Done when: against the test tenant (its fake model), a long reply streams on the phone without stutter, survives a switch to another app and back and a toggle of airplane mode, and the fold function's tests are green.

### 6. The composer (Mac mini)

As the web app's phone composer: a slim pill when idle, growing when focused; a round +, the model as a chip, the microphone, a round send.

1. Text with send; Enter makes a new line on the phone, as on the web.
2. The + sheet: photos (PhotosPicker) and files, uploaded through the upload route before the send as the web app does, each shown as a chip; Research and the other rows the web app has may open the web page in the app until built.
3. The model sheet: the models the person may pick, Auto first, greyed with the reason where the router policy says so, and the thinking levels under a Thinking heading (P10-19); a level keeps the sheet open, a model closes it.
4. Dictation with the phone's own recognizer (`SFSpeechRecognizer`, on the device when the phone offers it), following the web app's rules from P10-01: words still being heard show under the box, final words go in at the cursor, dictation never sends, Send while listening only finishes it, typing stops it, each error has a plain sentence. Ask for the microphone and speech permissions with plain reasons in `Info.plist`.

Done when: on the phone, the owner dictates a message, adds a photo, picks a model and a thinking level, sends, and the server's record of the turn shows the model, level and upload.

### 7. Cards (Mac mini)

Approval cards and sign-in cards as the web app shows them in a chat, answered in the app with the same calls. A sign-in card that asks for a password for a site: the password is typed into a secure field in the app and sent as the web app sends it, never logged, never kept in the app. Research's budget card (Add $5.00 and continue, or Finish).

Done when: against the test tenant, each kind of card is shown and answered, and the turn carries on.

### 8. Can't reach Keystone (Mac mini)

When neither address answers: a plain screen with the mark, "Keystone cannot be reached", which address was tried, and Try again. A chat already open stays readable and says it is offline. Coming back on the network retries by itself.

Done when: with Keystone stopped, then started, the screen shows and clears without a restart.

### 9. Web pages in the app (Mac mini)

Settings and the Chats table open the web app's own pages in a `WKWebView` inside the app, with the native session's cookie copied into the web view's cookie store, in the app's colours around them, with a native back button. Links outside Keystone open in Safari. The admin screens are not reachable from the app; a link to `/admin` opens nothing.

Done when: Settings opens signed in, a changed setting is seen by the native screens after going back, and the Chats table's delete works.

### 10. Away from home (Windows, the owner, then Mac mini)

**Before anything is reachable from outside**, on the Windows machine, in Keystone's own loop:

1. `test_tenant.load` off (its password is published in the repo; STATE.md, core 009), and the server restarted.
2. `server.secure_cookie` on.

The owner, in the Cloudflare dashboard:

3. A Cloudflare Tunnel from the Windows machine to `http://127.0.0.1:9080`, published as `ios.keystone.thekosars.com`. The tunnel's token stays on the machine, never in either repo.
4. An Access application in front of `ios.keystone.thekosars.com`, every path, with a policy that lets in his address only. Its session as long as he is willing (the Keystone session opened through Access ends when the Access token does: a day as Cloudflare ships it, up to a month).
5. The Access login method. **Google login does not work inside an app's web view** (Google refuses embedded browsers). Either the one-time PIN by email or another provider that allows it, or the app uses `ASWebAuthenticationSession`, which Google allows; step 10's spike settles which.
6. Then Keystone's side as `docs/runbooks/cloudflare-access.md` says: the team domain and audience tag, his email on his tenant, Access on, restart.

The Mac mini session:

7. A spike first: how the app gets past Access. Cloudflare puts its own login page in front of every request; a native URLSession request with no Access cookie gets a redirect to it. The likeliest way: open `https://ios.keystone.thekosars.com/` in a sign-in sheet (a `WKWebView`, or `ASWebAuthenticationSession` if the login provider needs it), let the person pass Access, read the `CF_Authorization` cookie for that host, keep it in the Keychain, and send it on every URLSession request (as the cookie, or as the `cf-access-token` header Cloudflare accepts). Then call `POST /api/v1/session/access`, which answers `signed_in` and sets Keystone's own cookie. When Access's token runs out, Cloudflare answers with its login redirect or a 403: the app shows the sign-in sheet again, never a broken screen.
8. Write the result in the journal; anything the server needs goes in `docs/SERVER-ASKS.md`.

Done when: on mobile data, Wi-Fi off, the owner opens the app, passes Access once, and is in Keystone; a request to `ios.keystone.thekosars.com/api/v1/session` from a computer with no Access cookie is refused by Cloudflare; at home the home address still signs in with the password.

### 11. The owner's day (the owner)

He uses it as his Keystone for a day, at home and away: chats, dictation, a photo, a card, Settings. What he finds goes in the app's journal and becomes the next items. This is P10-05's proof; a Windows session records it in Keystone's STATE.md.

## The owner's steps, in one list

| When | What |
|---|---|
| Step 0 | Install Xcode, add his Apple ID, Developer Mode on the phone, say the phone's iOS version, `gh` signed in on the Mac mini |
| Step 1 | Let Keystone be reached on the home network for the test (or let a Windows session do it) |
| Each week until he joins | Plug the phone into the Mac mini and press Run, when the app stops opening |
| Step 10 | The tunnel, the Access application and its login method, Keystone's Access settings |
| Step 11 | A day of use |
| Whenever he decides | Join the Apple Developer Program: then notifications, passkeys and TestFlight become possible |

## Not in this plan

- Admin screens, Android, iPad layouts, the App Store and TestFlight, offline chats.
- Notifications, Share to Keystone, widgets, Siri, passkeys in the app: after the first version, and the first three after the Developer Program.
- Native Settings and Chats: rebuilt one screen at a time later, each its own item.

## Risks

| Risk | What we do |
|---|---|
| The session cookie does not travel in URLSession | Step 1 finds out before screens are built; the fix is a server ask with a decision record, never a workaround in the app |
| Access cannot be passed from inside the app with his login provider | Step 10's spike; the one-time PIN or `ASWebAuthenticationSession` |
| The native screens drift from the web app | Each screen's journal entry names the web screen and Keystone decision it follows; the app's journal notes Keystone changes it has caught up with |
| A web page in the app looks foreign | App colours around it, a native back button; it is a stopgap per screen |
| Keystone faces the internet | Test tenant off and secure cookies on before the tunnel; Access on every path; checked from outside in step 10 |

## Handing this to the Mac mini

The brief and this plan are on the `ios` branch of the Keystone repo, which is `reboot` with these two files added. Changes to the plan go on `ios`; it is merged into `reboot` only when the owner says so. In a Claude Code session on the Mac mini, in an empty folder:

    You are building the Keystone iPhone app. Clone jonathanmkosar/keystone at branch
    ios (read-only; never commit to it). Read docs/briefs/phone-app.md, then
    docs/plan/SPEC-ios-app.md, then the Keystone docs they point to. Work the plan's
    steps in order, starting at step 0: create the private repo jonathanmkosar/keystone-ios
    and its AGENTS.md as the plan says. Each step ends with tools/check.sh green, a journal
    entry and a commit authored as the owner with no agent attribution. Anything the
    Keystone server must change goes in docs/SERVER-ASKS.md and waits for the owner. Ask the
    owner for the steps marked as his and keep building what does not depend on them.
