# P15-04. Views and view sets

Status: provisional, on the owner's answers A3 to A5 (built as recommended), on whether the memory pass stops without the Memory view (decision 1056), and on the mockups for the three screens (decision 1057)
Lane: core + interface
Depends on: P15-03
Owner gate: The owner's answers A3, A4 and A5.
Built without the gate: Everything on the assumed answers, behind the settings, provisional.
Scope: The view list, view sets, the five `views.` settings, the door's check and the tool registry's, held schedules, `GET /api/v1/me/views`, the sidebar and submenus drawn from it, and the three screens. The tool part touches the agents lane's `internal/tools`: say so in the journal.
Proof: A person on `simple` is refused the routes and tools outside it, sees only their views, and has their schedules held. They hide and reorder their own views and cannot add one.

See `docs/plan/SPEC-router-and-admin.md`, Part 2, "Views", for the design this item delivers; `docs/plan/PLAN.md` for the intent; and `docs/plan/PARALLEL.md` for lanes and gates.

## Plan

Branch `core/p15-04-views`, cut from `main` on December 20, 2026. Built on the assumed answers A3 (a view that is off has its routes and tools refused), A4 (named view sets, with additions and removals for each person) and A5 (a few people; `simple` is chat, projects, artifacts and general settings), so the item ends provisional on them. Keystone ships permissive: a person with no set chosen is on `full`, sees and may use everything as before, and nothing changes for anyone until an admin chooses a set. Other lanes are building at the same time, so new code goes in new files and shared files gain lines.

The contract first:

- `GET /api/v1/me/views`: the signed-in person's views in their own order, each with its id, label, parent, screens, whether it is always on and whether they hid it; the set they are on; and the views they lack, by id, label and screens, so a screen can say so.
- `GET /api/v1/admin/view-sets` and `PUT /api/v1/admin/view-sets`: the view list and the named sets. The body names one set and its views, or removes it. `full` is every view and cannot be changed; `simple` can be changed and not removed. A change is in the admin audit log with its old and new value.
- `GET /api/v1/admin/people/{id}/views`: the person's set, additions and removals, and each view with whether the set gives it and whether they have it. Their log records the read. The change is made with the existing `PUT /api/v1/admin/people/{id}/settings`, which now refuses a set that is not there and a view that is not one (400 `bad_value`).
- Every route of a view carries the view's id, and the OpenAPI document shows it as `x-keystone-view`. A route of a view the person lacks answers 403, code `view_off`.

Then the server:

- `internal/views` (new): the view list as data (id, label, parent, screens, route rules as method and path prefix, tool names, always on), the shipped sets, how a person's views are worked out from the set, `views.add` and `views.remove`, and their own `views.hidden` and `views.order`. It imports the settings and no content package, so `internal/adminview` may use it.
- `internal/tenant`, a new file: `view_sets` in `keystone.json`, read from disk at each read and written keeping every field it does not know, as the install's setting values are.
- The five `views.` settings in `settings/core.json`: `views.set` (full), `views.add`, `views.remove` (`tenant-admin`), `views.hidden`, `views.order` (`tenant`).
- The door: `api.Route.View` and `api.Options.ViewOff`. `internal/api` still reads no setting; `internal/app` marks each route with its view and gives the door the function that asks `internal/views`. The refusal is inside `audit.Wrap`, so it is in the person's own log.
- The tool registry: `tools.Call.Withheld`, the words a model reads for a tool that is withheld, refused in `Registry.run` before anything else, so the server's tools, the knowledge lookups and the connectors' tools are all held by it. `internal/tools` still reads no setting. The turn leaves a withheld tool out of what a call offers and sets `Withheld` on a call that names one anyway (`turn.Options.Withheld`, given by `internal/app`). This is the part in the agents lane's and the chats lane's code: a field and a three-line refusal in `internal/tools/tools.go`, and one line each in `internal/turn`'s `config.go`, `context.go`, `tools.go` and `approvals.go`. The approval rule, the step review and the fixed rules are not touched.
- Schedules: `schedules.Options.Hold`, asked beside the two pause switches. A person without `scheduled` keeps every schedule, none starts a run, and the due times that pass are moved on and not made up.
- Memory: a person without `memory` has no memory pass either (`turn.Options.SkipMemory`), so nothing new is remembered that they cannot see or forget. Provisional, and a question for the owner.

Then the screens, provisional on mockups that do not exist:

- A small store of the person's views (`views.ts`), read once after sign-in. Until it is read, and if it cannot be read, everything is drawn as before: the server refuses, the page only hides.
- The side menu draws its places from it, in the person's order; a screen of a view the person lacks says so in place of the screen; Settings leaves out the pages of views that are off; the parts of a chat that call a view's routes are not drawn.
- Settings → Appearance → Menus: hide and reorder your own views.
- The admin's A person → Views, and the admin's View sets.

Proof: Go tests for the list, the sets and the resolution; the door on the real handler (a person on `simple` is refused every route of a view outside it and none inside it, and the refusal is in their log); the tools (not offered, and refused when named); a held schedule; a person hiding and reordering, and refused `views.add`; and a standing check `views` in `verify` that walks all of it on a throwaway install and holds every route rule to a real route. `verify` green.

## Result

Built on December 20, 2026 on `core/p15-04-views`. `docs/architecture/views.md` describes it; decisions 1052 to 1057; journal core 037.

- The contract: `GET /api/v1/me/views`, `GET` and `PUT /api/v1/admin/view-sets`, `GET /api/v1/admin/people/{id}/views`, and `x-keystone-view` on every route a view owns.
- `internal/views` holds thirteen views as data, the sets `full` and `simple`, and how one person's views are worked out. The admin's own sets are in `keystone.json`.
- A view that is off is refused at the door (403 `view_off`, in the person's own log), its tools are not offered and are refused by the registry, its schedules are held, and without Memory the memory pass does not run.
- The side menu, the sections and pages of Settings and the parts of other screens are drawn from the person's views. Settings, Appearance, Menus hides and reorders; the admin has A person, Views and View sets.
- A person with no set chosen is on `full`: the `views` check in `verify` holds that no view is off for them, no tool is withheld, no schedule is held and the memory pass runs, and `views.test.ts` that every place and screen is drawn as before.

Changed from the plan: `GET chats/{id}/memory` is no view's, since the page learns from it that a chat is incognito and deletes it when it is left. Settings keeps its own order; only the side menu's rows move.

Left: the owner's answers; mockups; the iPhone app, which does not read `me/views` yet.
