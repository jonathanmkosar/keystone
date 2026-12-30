# Views and view sets

Folders: `internal/views` (the list, the sets, what one person has, and the hooks), `internal/viewsapi` (the person's route), `internal/tenant/viewsets.go` (the file), `internal/api/views.go` (the door), `internal/adminview/views.go` and `internal/adminapi/views.go` (the admin's routes), `internal/app/views.go` (the wiring), `internal/turn/withheld.go` (the tools of a turn). Screens: `web/app/src/views.ts`, `viewsCalls.ts`, `ViewGuard.tsx`, `SettingsMenus.tsx`, `AdminViews.tsx`, `AdminViewSets.tsx`, `adminViewRules.ts`, `adminViewsCalls.ts` and `views.css`.

P15-04. The design is `docs/plan/SPEC-router-and-admin.md`, Part 2, "Views and view sets", with the admin account of [admin.md](admin.md) and the admin's settings of [admin-settings.md](admin-settings.md). Decisions [1052](decisions/1052-a-view-is-data-and-a-route-carries-its-view.md) to [1057](decisions/1057-the-page-draws-everything-until-it-knows-and-hiding-only-tidies.md).

Provisional on three answers the owner has not given (`docs/plan/STATE.md`, A3 to A5), built on the recommended ones: a view that is off has its routes and tools refused, not only hidden (A3); views are given by named sets with additions and removals for one person (A4); a few people use an install, and `simple` is chats, projects, artifacts and general settings (A5).

## What a view is

A part of Keystone a person may or may not have. It is plain data (`views.View`): an id, a label, the view whose menu it is drawn in, its screens, the API routes that are its own, the tools that are its own, and whether it is always on.

| View | Under | Screens | Routes that are its own | Tools that are its own |
| --- | --- | --- | --- | --- |
| `chat` (always) | | `/`, `/chats` | none | none |
| `projects` | | `/projects` | `projects…`, `chats/{id}/project` | |
| `artifacts` | | `/artifacts` | `artifacts…`, `chats/{id}/artifacts…`, `chats/{id}/visuals…` | `create_artifact`, `update_artifact`, `read_artifact` |
| `tasks` | | `/agents` | `chats/{id}/tasks…`, `chats/{id}/subagents…`, `chats/{id}/research…`, `research…` | `start_background_task`, `run_subagents`, `propose_research` |
| `scheduled` | | `/scheduled` | `schedules…`, `wiki-jobs…` | |
| `brief` | | `/brief` | `brief…`, `state…` | |
| `money` | | `/money` | `money…` | `read_money` |
| `skills` | | `/skills` | `skills…`, `hooks…` | `load_skill`, `save_skill`, `save_hook` |
| `memory` | | `/memory` | `memory…`, `knowledge/embeddings…` | every knowledge lookup |
| `connectors` | | | `GET connectors…`, `chats/{id}/connectors…` | every connector's tools |
| `settings.general` (always) | | `/settings` | none | none |
| `settings.models` | Settings | `/settings/models` | a change under `models…`, `secrets…` | |
| `settings.approvals` | Settings | `/settings/approvals` | a change under `tools…` | |
| `settings.connectors` | Settings | `/settings/connectors`, `/settings/web-search` | a change under `connectors…`, `google…`, `web-search…` | |
| `usage` | Settings | `/settings/usage` | `usage…` | |
| `operations` | Settings | `/operations` | `operations…` | |

Paths are under `/api/v1/`; `…` means the path and everything under it. A rule may name methods: "a change" is `POST`, `PUT`, `PATCH` and `DELETE`.

Three things follow from the list being data.

- **A route has at most one view.** `views.OfRoute` gives the first view whose rule covers a route. A route no view owns is open to every person.
- **A route a chat needs whoever the person is stays with the chat.** The model picker reads `GET models`; an approval card names a tool from `GET tools`; the page learns that a chat is incognito from `GET chats/{id}/memory`, and closes it by that when it is left. Those are no view's, and only the routes that change models, keys and policies are the Settings views' (decision 1052).
- **Some routes are left open on purpose**: the session, `me/views`, the person's own settings and profile, the chats and their turns, approvals and files, styles, shares, incognito, the agents pause switch (a person can always stop their own agents), and the Waymarks tokens. `web_search`, `web_fetch` and the built-in tools belong to no view.

`chat` and `settings.general` are always on: without them there is nothing to sign in to and nowhere to sign out. An always-on view owns no route and no tool, so nothing of it can be refused. `verify` holds that.

## Sets, and what one person has

A **view set** is a name and a list of views. Two ship:

| Set | Views | Can the admin change it |
| --- | --- | --- |
| `full` | Every view. | No. It is worked out from the list, so a view a later item adds is in it. |
| `simple` | `chat`, `projects`, `artifacts`, `settings.general` | Yes, and put back as shipped. It cannot be removed. |

The admin may make sets of their own. A name is lower-case letters, digits and hyphens, at most 32. Every set holds the always-on views, said or not. Only what the admin has changed is stored, in `keystone.json` beside the people (decision 1053):

```json
{ "view_sets": { "family": ["chat", "scheduled", "memory", "settings.general"] }, "tenants": [ ... ], "version": 1 }
```

`internal/tenant` reads it from disk at each read, changes only its own object at each write, and keeps every field it does not know (`Install.ViewSets`, `ChangeViewSets`). It reads no setting.

Five settings say what one person has (`settings/core.json`):

| Setting | Scope | Ships as | What it is |
| --- | --- | --- | --- |
| `views.set` | `tenant-admin` | `full` | The person's set. |
| `views.add` | `tenant-admin` | empty | Views this person has on top of their set, by id, with commas. |
| `views.remove` | `tenant-admin` | empty | Views this person does not have, whatever their set says. |
| `views.hidden` | `tenant` | empty | Views the person has hidden from their own menus. |
| `views.order` | `tenant` | empty | The person's own order for their menus. |

`views.Resolve` works it out, in this order: the set's views (none, if the set is not there); plus `views.add`; minus `views.remove`, which wins; plus the always-on views. `views.hidden` and `views.order` are then cut down to views the person has, so neither can give one. A view the person hid is still theirs: its routes answer. Hiding tidies a menu.

- **A person with nothing chosen is on `full`** and has every view. Nothing changes for anyone until an admin chooses a set (Keystone ships permissive).
- **A set that is gone gives nothing, never everything.** A person whose `views.set` names a set the admin has since removed has the always-on views and their additions, and the admin's screen says the set is gone (decision 1053).
- **A person cannot give themselves a view.** `views.set`, `views.add` and `views.remove` are `tenant-admin`: the person's own settings route refuses them (403), as it does every admin setting.
- **The admin's values are checked.** A set that is not there, or an id that is no view, is refused with 400 `bad_value` before anything is written (`adminview.checkViewsValue`).

`views.For(ctx, in, s)` reads one person's five settings and the sets and answers a `views.Person`. A person on `full` with nothing added or removed is answered without reading `keystone.json`.

## A view that is off

### Its routes are refused

`app.markViews` writes each route's view on it as the server assembles its routes (`api.Route.View`), and the contract says so: a marked route carries `x-keystone-view` in `docs/api/openapi.json`. The door (`internal/api`) asks `Options.ViewOff` for a marked route once the session is known, and answers

    403 {"code": "view_off", "message": "This is not part of your Keystone. Ask the admin if you need it."}

before the route's handler runs. `internal/api` still reads no setting: `internal/app` hands it `views.Gate.Off`. The refusal is inside the audit wrap, so it is in the person's own log as a refused call. If a person's views cannot be read the answer is 500, never the route. `api.Check` refuses, at start, a mark on a door or an admin route.

### Its tools are withheld

A tool is its view's by name (`View.Tools`) or by kind (`View.ToolKinds`: every knowledge lookup is the memory view's, every connector's tool the connectors view's). For a person without the view (decision 1054):

1. **It is not offered.** `turn.Runner.withoutWithheld` takes it out of what a step's model call is sent.
2. **It is not asked about.** A call of it gets no approval card; it goes straight to the registry.
3. **The registry refuses it.** `tools.Call.Withheld`, set by the turn, is the first thing `Registry.run` looks at: a withheld call is refused before the tool is looked up, whatever approval it carries, and recorded as refused. The model is told (`views.WithheldText`): "The tool X was not run. It is not part of what this person has in Keystone, so it is not available. Do not try it again; say so if the person asked for it."

This touches the agents lane's `internal/tools` in two places (the field and the refusal) and changes nothing of the approval rule, the step review or the fixed rules: a withheld tool only ever runs less.

A sub-agent's, a background task's and a schedule's turns go through the same runner, so they are held to the same views.

### Its schedules are held

`schedules.Options.Hold` is asked for each person as the scheduler looks for due schedules. Without the scheduled view a person keeps every schedule; none starts a run; a due time that passes is moved on and not made up when the view returns, as with the person's own pause switch (decision 1055). If the views cannot be read, the schedules are held.

### The memory pass does not run

Without the memory view nothing new is remembered: `turn.Options.SkipMemory` answers true (decision 1056, provisional, an owner question in `STATE.md`). What Keystone already remembers is kept, and still reaches a chat's context as before.

## Routes

| Route | Door | What it does |
| --- | --- | --- |
| `GET /api/v1/me/views` | A person's | The person's set, the views they have in their own order (`id`, `label`, `parent`, `screens`, `always`, `hidden`), and the views they lack (`id`, `label`, `screens`), so a screen can say "not part of your Keystone" in place of "not found". No view's own. |
| `GET /api/v1/admin/view-sets` | The admin's | Every view (id, label, parent, note, screens, routes as text, tools, tool kinds, always) and every set (`name`, `views`, `shipped`, `fixed`, `changed`). |
| `PUT /api/v1/admin/view-sets` | The admin's | `{"name", "views"}` makes or changes a set; `{"name", "remove": true}` removes one of the admin's, or puts `simple` back as shipped. 400 `bad_set` for a name or a view that is none; 403 `fixed_set` for `full`, and for removing a set that ships unchanged; 404 `not_found`. In the admin log with the views before and after, as `view_sets.<name>`. |
| `GET /api/v1/admin/people/{id}/views` | The admin's | What the person is given: their set, whether it is gone, the additions and removals, every set's name, and each view with `in_set`, `added`, `removed` and `on`. Never what the person hid or their order: those are theirs. Their log records the read, `{"by", "read": ["views"]}`. |

The admin gives a person a set, an addition or a removal through the route P15-03 built, `PUT /api/v1/admin/people/{id}/settings`, with the three `views.*` keys: each change is in both audit logs with its old and new value. The person changes `views.hidden` and `views.order` through their own `PUT /api/v1/settings/{key}`.

The shapes are in `docs/api/openapi.json`: `viewsapi.Reply`, `adminapi.ViewSetBody`, `adminapi.ViewSetsReply`, `adminview.ViewSets`, `adminview.PersonViews`.

## Screens

Provisional on the mockups: there is no drawing of any of these.

- **The person's menus.** `views.ts` reads `GET me/views` once after sign-in and again when the window is looked at again. The side menu, on a computer and on a phone, draws only views the person has and has not hidden, in their order; Settings leaves out the sections and pages whose view is off or hidden, and keeps its own order. A screen of a view that is off is not drawn: `ViewGuard` says "This is not part of your Keystone", with a way back to the chats, and in Settings the sections stay beside it. `InView` leaves out the parts of other screens that call a view's routes: the project chip and the projects in the side menu and the menus of a chat, the connectors menu, the tasks and research panels and controls, the artifact panel and a diagram's Save, the usage ring, the Operations and Waymarks notices, and the links to Models and keys and to Connectors in their pickers. A quick button that leads to a view the person lacks is left out (`Suggestions.tsx`).
- **Settings → Appearance → Menus** (`/settings/menus`): each view the person has and may hide, with Show or Hide, and Up and Down for a row of the side menu. It writes `views.hidden` and `views.order`, which have no row of their own in Settings (`drawnApart`, `settingsView.ts`).
- **Admin → People → a person → Views** (`/admin/people/{id}/views`): the person's set, and each view with a switch and whether it stands as the set says, is added or is taken away. A switch changes only `views.add` and `views.remove`, and goes back to the set where that is enough (`adminViewRules.ts`).
- **Admin → View sets** (`/admin/view-sets`): each set with its views; the admin's own can be made, changed and removed, `simple` changed and put back, `full` only read.

The page hides; the server refuses. Until the page has read the views, and if that read fails, it draws everything, and the routes still answer 403 for what is off (decision 1057).

## Checked by

- `go test ./internal/views`: the list is whole (ids, parents, one owner for each route, tool and screen); `Resolve` for each case, a removal winning over an addition, an always-on view that cannot be removed or hidden, an order that names a view the person lacks; sets made, changed, removed and put back, and `full` fixed; the gate for one person and another.
- `go test ./internal/tenant`: `view_sets` kept in `keystone.json` with fields another program wrote.
- `go test ./internal/api`: a marked route refused with `view_off` before its handler, inside the audit log; a mark on a door or admin route refused at start; a gate that fails answers 500.
- `go test ./internal/tools` and `./internal/turn`: a withheld call refused by the registry whatever its approval; a withheld tool not offered and, when the model calls it anyway, refused with no approval card.
- `go test ./internal/schedules`: `Hold` keeps every schedule, runs nothing while it holds or cannot answer, makes up nothing afterwards, and the schedule runs at its next due time.
- `go test ./internal/app`, on the real handler: every view's rule covers a served route and every tool it names is a server tool; a person on `simple` refused every route outside it and none inside, with the refusal in their own log; hide and reorder; a person cannot add a view; the admin adds and takes away for one person; the sets made, changed and removed in the admin log; a person on a removed set; schedules held with the view off and not made up; and the tools a turn is offered on `full`, on `simple` and with artifacts taken away.
- `verify`, the `views` check (`tools/verify/views.go`): the list against the served routes and tools, what ships, and a walk with two people on the real handler, one on `simple`.
- `verify`, the `admin isolation` check: the new admin routes are refused to a person's token and are in the admin log.
- `web/app`: `views.test.ts`, with the view list read from `internal/views/views.go` so the two cannot part: on `full`, and before the views are read, every place and screen is drawn as it was before there were views; on `simple` only its own; hiding, order, and what the admin's switch changes.

## Not here yet

- **Settings' own order.** `views.order` may name a page of Settings, and the route gives the views in that order, but Settings draws its sections and pages in the order it ships.
- **A setting of a view that is off** is still found by the search in Settings and can be changed: it is the person's own value, and does nothing without the view.
- **A link from one screen to a view that is off** (Operations to Scheduled, a failed reply's Reconnect) is still drawn, and opens the words that say so.
- **The first moment after sign-in.** A person on fewer views sees the whole side menu until the views are read.

- **A task that is already running.** Taking the tasks view away refuses its routes and withholds its tools from the next step; a background task or research run already under way is not stopped. The person's pause switch, which no view owns, still stops it.
- **A schedule's `held` flag** does not say a schedule is held for its view. Nobody can read it while the view is off.
- **Recall.** Without the memory view, pages already remembered still reach a chat's context.
- **The phone app.** `GET me/views` is in the contract; the iPhone app does not read it yet, and is refused with `view_off` like any client.
- **A person's own `views.hidden` and `views.order`** are not checked when set: an id that is no view, or a view the person lacks, is passed over when read.
