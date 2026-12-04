# Brief: Keystone as an iPhone app

Type: new (a native iPhone app in Swift, in a repo of its own, talking to the Keystone server)
Requester: the owner
Owner: the owner
Status: clear
Last updated: December 4, 2026

## The ask

"I want to put Keystone as a phone app and sideload it as needed or use the developer program. Can we use the current design and get that done."

Then: "a real iphone app i assume in swift. eventually we can put in apple store if things make sense later. just iphone for now."

(Spelling tidied; the words are his.)

## The problem

Keystone on the phone today is a browser tab on the home network: an address to type, browser bars around it, no icon, and no way in from outside the house. The owner wants a real iPhone app, written in Swift, in the design he already approved, that he can use at home and away.

## Why now

Phase 10's proof is "Jonathan uses Keystone from the phone for a day" (P10-05). The phone layouts exist in the web app; the app itself, and a way to reach Keystone from outside, do not.

## Done looks like

- An app named Keystone with the mark as its icon is on the owner's iPhone, installed from the Mac mini with his free Apple account.
- He signs in once and stays signed in for as long as a Keystone session lasts.
- Natively in SwiftUI, in the approved design, light and dark:
  - Sign-in.
  - The side menu: Pinned, Projects, Recents, New chat.
  - A chat, with the reply streaming in as it is written, its tool steps and sources.
  - The composer: text, dictation through the iPhone's own speech recognizer, photos and files, the model and thinking menu.
  - Approval cards and sign-in cards, answered in the app.
  - A "Keystone cannot be reached" screen with Try again.
- Settings and the Chats table open the web pages inside the app, signed in, until each is built natively. The admin screens are not in the app at all.
- All of the above works on home Wi-Fi and on mobile data, through Cloudflare Tunnel at `ios.keystone.thekosars.com` with Cloudflare Access in front of Keystone.

The plan is `docs/plan/SPEC-ios-app.md`.

## Out of scope

- A new look. The SwiftUI screens follow `design/README.md` (tokens, mark, colours), the mockups in `design/screens/`, and the phone layouts as built in the web app.
- Android (the owner: "just iphone for now"). iPad layouts.
- The App Store and TestFlight for now. The app is built so it could pass review later: no private APIs, nothing that works only sideloaded.
- Notifications, until the owner joins the Apple Developer Program; a free account cannot receive them.
- Share to Keystone, widgets and Siri: later, once the first version is in use.
- Offline use. Without Keystone the app shows the can't-reach screen; it keeps no chats of its own.

## Constraints

- **Mac mini builds it.** Xcode runs only on a Mac. The app work runs in a Claude Code session on the Mac mini, where Xcode, the simulator and the phone's cable are. Server work stays in this repo on Windows.
- **Free Apple account until the owner signs up.** The app stops opening after 7 days and is reinstalled from the Mac; at most three such apps at a time; no notifications.
- **A repo of its own.** Keystone's rules carry over into its `AGENTS.md`: no agent attribution in commits, invented data only in fixtures and tests, no keys or tokens, and here also no signing certificates, provisioning profiles, Apple team IDs or tunnel tokens committed.
- **The server is the source of truth.** The app keeps nothing that matters only on the phone. It uses Keystone's API as the web app does (`docs/architecture/api.md`, streaming over server-sent events as in `web/app/src/sse.ts`). Anything the app needs that the API lacks is a server change in this repo, through `verify` and the normal release.
- **Values someone might change are settings**, in the app's own settings file or read from the server, not constants: the server address, timeouts, the design tokens.
- **Before Keystone faces the internet:** `test_tenant.load` is off (its password is in this repo), Access is in front of every route, and the owner's account is the only one Access lets through until the sign-in brief decides otherwise.
- The owner's phone is an iPhone; its iOS version sets the app's lowest target.

## What already exists

- Keystone's API, sessions of thirty days, and sign-in by password, by passkey (built, off, unproven) and by Cloudflare Access (built, off for Keystone, on for the owner's Waymarks). `docs/architecture/api.md`, `docs/architecture/signin.md`.
- The web app's phone layouts (P10-07, P10-14 to P10-19): the reference for how each screen behaves.
- The design: `design/README.md`, `design/tokens-draft.json`, `design/mark/`, `design/screens/`.
- P10-05 "Phone layouts and access", todo, waiting on this decision about access from outside.
- `docs/briefs/one-sign-in-and-data-ownership.md` (fuzzy), choosing the front door for all the apps. This app uses Cloudflare Access now and follows that brief when it settles.

## Terms

- **Sideload**: install on the iPhone from Xcode without the App Store, signed with an Apple account.
- **Native**: drawn in SwiftUI, not a web page.
- **Web page in the app**: a Keystone web screen shown inside the app (a WKWebView) with the app's session, for screens not yet native.
- **First version**: the list under "Done looks like".

## Decisions

| Decision | Why | Hard to reverse? | Owner |
|---|---|---|---|
| A native iPhone app in Swift | The owner's choice; leaves the App Store open | Somewhat | The owner, December 4, 2026 |
| iPhone only for now | His phone | No | The owner, December 4, 2026 |
| Built so it could go to the App Store later | "If things make sense later" | No | The owner, December 4, 2026 |
| Screens native in SwiftUI; the rest as web pages in the app until rebuilt | Native now as he asked, without rebuilding all of Settings first | Yes: a second set of screens to keep in step with the web app | The owner, December 4, 2026 |
| First version as listed under "Done looks like" | Recommended and accepted | No | The owner, December 4, 2026 |
| Work and builds on the Mac mini | Xcode needs a Mac | No | The owner, December 4, 2026 |
| Free Apple account now, Developer Program later | He signs up later | No | The owner, December 4, 2026 |
| Away from home in the first version, through Cloudflare Tunnel and Access | Like his Waymarks | Yes: Keystone reachable from the internet | The owner, December 4, 2026 |
| A repo of its own | The owner's choice | No | The owner, December 4, 2026 |

## Risks

- Two sets of screens drift apart -> each native screen names the web screen and decision it follows; a change to one is noted in the other repo's journal. Screens with many settings stay web pages.
- The API was written for one client, the web app, and may assume browser cookies or same-origin -> the first plan step reads `api.md` and `signin.md` and lists what the app needs that the server lacks (a session token for a native client, Access login inside the app).
- Cloudflare Access needs a browser sign-in -> the app opens Access's login in a system web sheet once and keeps the result; the plan checks how Access hands a native app its token.
- Opening Keystone to the internet exposes everything behind it -> Access in front of every route, the test tenant off, and a check that a request without Access is refused, before the tunnel goes live.
- The 7-day expiry stops the app at a bad moment -> the owner joins the Developer Program when that gets old; nothing in the code changes.

## How we will prove it works

- In the simulator on the Mac mini: each first-version screen against a stand-in Keystone, with tests for sign-in, streaming, the composer and the cards.
- On the owner's iPhone: he opens it from the icon, signs in, dictates a message and gets a streamed answer, answers an approval card, opens Settings, on home Wi-Fi and again on mobile data.
- A request to Keystone through the tunnel without Access is refused.
- Then P10-05's proof: he uses it for a day.

## Release and sign-off

The owner signs off on his phone. The app ships by installing from Xcode on the Mac mini. Server changes go through `verify` and the normal Keystone release. Opening the tunnel is the owner's step and his approval.

## Open questions

| Question | Owner | Blocks start? |
|---|---|---|
| ~~The new repo~~ `keystone-ios`, private | The owner, December 4, 2026 | Settled |
| The iPhone's iOS version and the Mac mini's macOS version, and that Xcode is installed | The owner | Yes, for builds |
| ~~The address through the tunnel~~ `ios.keystone.thekosars.com` | The owner, December 4, 2026 | Settled |
| ~~When he joins the Developer Program~~ Only when something needs it (notifications, passkeys in the app, TestFlight, or the 7-day reinstall gets old) | The owner, December 4, 2026 | Settled |
| Which login Cloudflare Access uses for Keystone (Google login does not work inside an app's web view) | The owner | No for home; yes for away from home |

## Log

- December 4, 2026: round 4. Admin screens left out of the app; repo `keystone-ios`, private; address `ios.keystone.thekosars.com`; Developer Program only when needed. Plan written.
- December 4, 2026: round 3. All recommendations accepted; own repo. Status clear.
- December 4, 2026: round 2. Native SwiftUI, Mac mini, Developer Program later, away from home in v1.
- December 4, 2026: round 1. Native Swift app, iPhone only, App Store possibly later.
- December 4, 2026: brief started from the ask, STATE.md, P10-05 and the sign-in brief.
- What this run missed: nothing known yet.
