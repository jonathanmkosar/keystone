# 0851. The person signs in in a view of the agent's browser, polled twice a second, and their typing is written nowhere

November 28, 2026 · decided in P10-09

## The question

How does a person sign in to a site in the agent's browser, which is headless and runs on the server, from any device, without Keystone ever keeping what they type?

## The decision

- **A view of the agent's browser, inside Keystone** (the brief's recommended answer, provisional): Settings → General → Browser use → Signed-in sites, Add a site or Sign in again. The server starts the person's browser in a mode of its own, the person's (`modeView`), with their kept sign-ins, and opens the site's front page.
- **One route, polled about twice a second**, `POST /api/v1/browser/signin/frame`: it carries the person's clicks, wheel turns and keys since the last poll, in order, and answers with the number of a fresh screenshot, the address and the title; the page reads the screenshot from `GET /api/v1/browser/signin/shots/{shot}`, because its content policy (`default-src 'self'`) takes no `data:` or `blob:` image. Only the last screenshot is kept, in memory. The events are handed to a goroutine of the view that sends them over the pipe, so a poll takes as long whatever it carries.
- **The typing is written nowhere.** The events are in the request's body, which the API's log and audit entry never hold (they hold the method, the path, the status and the time). Because the page polls at a steady pace whether or not the person types, the number of calls says nothing about the typing; because the events are sent in the background, neither does a call's time. No event is logged, recorded, kept in memory beyond the send, or shown to a model; an event that is refused is refused without quoting it.
- **Two audit entries**, of the kind `api` with the actions `browser sign-in opened` and `browser sign-in closed`: the site, how it closed (done, cancel or idle) and the names of the cookies kept, by site, never a value.
- **The model is not in this loop.** No tool opens the view, no approval card stands in for it, and a tool call while it is open is refused with "the agent's browser is in use by the person just now".
- **Done, Cancel, idle.** Done keeps the listed sites' cookies (decision 0852) and closes the browser; Cancel closes it and keeps nothing of the session; `agents.browser_signin_idle` (10 minutes, install) with no event closes it as Cancel, and writes its entry at once through the install, or at the person's next call to the browser when the pool has no install.

## Why

- **From any device.** A window on the server's screen would need the person at the server. A screenshot and relayed events work from a phone and from another room, and need nothing but the routes Keystone has.
- **Polling, not a socket.** The standard library has no WebSocket server and `go.mod` takes nothing new; a steady poll also hides the rhythm of the typing, which one request per key would show in the logs.
- **Batches, not keys.** A password's length is a secret too; one request per key would write it in the server's log and the audit log.

## What it costs

- A key reaches the page up to half a second after it is pressed, and the screenshot lags by one poll.
- Two calls a poll (the poll and its screenshot), each with two audit entries of the kind `api`: about eight rows of method, path and status a second while the view is open, some 4800 for a 10-minute sign-in.
- Paste does not reach the page (the browser's clipboard is its own), and a passkey cannot be used: the virtual authenticator stays empty (the spec, "Not in this item").
