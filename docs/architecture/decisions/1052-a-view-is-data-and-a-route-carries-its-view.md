# 1052. A view is data, a route carries its view, and the door refuses it

December 20, 2026 · decided in P15-04 · provisional on answer A3, assumed: a view that is off has its routes and tools refused, not only hidden

## The question

P15-04 gives each person the parts of Keystone an admin chooses. A part that is "off" could be only hidden in the page, or refused by the server. If it is refused, something must say which of some 300 routes belong to which part, and every lane adds routes.

## The decision

**A view is plain data in `internal/views`: its screens, its route rules and its tools. Each route is marked with its view once, as the server assembles its routes, and the door refuses a marked route to a person without the view.**

- **One list.** `views.View` holds route rules (a path prefix, and the methods when only some are the view's). `app.markViews` writes `api.Route.View` from `views.OfRoute`. No handler names a view and no lane's route file changes.
- **The door asks.** `internal/api` gains `Route.View` and `Options.ViewOff`, a function. It reads no setting, as before; `internal/app` hands it `views.Gate.Off`. The answer is 403 `view_off`, before the handler, inside the audit wrap. A view that cannot be read answers 500, never the route.
- **The contract says it.** A marked route carries `x-keystone-view` in `docs/api/openapi.json`, so a client can tell which of its calls a person may be refused.
- **A route the chat needs stays with the chat.** `GET models` feeds the model picker and `GET tools` an approval card, whoever the person is, and `GET chats/{id}/memory` is how the page knows a chat is incognito: refused to a person without Memory, the chat would wear no mark and would not be deleted when it is left. Only the routes that change models, keys and policies are the Settings views'. The agents pause switch is no view's: a person can always stop their own agents.
- **Always-on views own nothing.** `chat` and `settings.general` have no route and no tool, so nothing of them can be refused.

## Why

- **Refused, not hidden**, is the recommended answer to A3: an admin who gives a child `simple` means it, and a hidden menu is one typed address away.
- **Data, so it can be checked.** `verify` walks every marked route with a person on `simple` and fails if one answers anything but `view_off`, and fails if a rule covers no served route, which is what a renamed route would leave behind.
- **Marked at assembly, not in each handler**, so a route cannot forget to ask, and a lane that adds a route under a view's path is covered with no change.
- **Permissive as shipped.** With nothing chosen a person is on `full` and the gate answers without reading the install's file.

## What it costs

- **A new route under a path no rule covers is open to everyone.** The list has to be kept; nothing fails when a lane adds a screen that ought to be a view.
- **One read of five settings for each call to a marked route**, and of `keystone.json` for a person not on `full`.
- **The rules are prefixes.** A view cannot own one route in the middle of another view's path without a rule listed before it.
