# Settings screens

Folders: `internal/settingsapi`, and the screens in `web/app/src/`

A person makes Keystone theirs from the browser: they store a provider key, register a model, write their profile and change a setting. This part is the routes that do those four things and the screens under `/settings` that call them. It was built in P11-01 and is provisional: see "Provisional" at the end. Since P11-04 the General screen shows each setting as a name, one short line and its value, with the long explanation one step away: see "How General is drawn".

Before it, a key and a model were set from the command line only (`tools/tenant secret`, `tools/tenant model`), and the profile and a person's own settings had no way in at all. The commands still work, and the [model runbook](../runbooks/adding-a-model.md) still describes them.

## The routes

`internal/settingsapi` exports `Routes()`, and `internal/app/app.go` adds them to the one list ([api.md](api.md)). Each acts for the signed-in person on their own tenant, with the store the shell hands it. There is no admin role in the API yet, so every call is made as the person.

| Route | What it does |
| --- | --- |
| `GET /api/v1/settings` | Every setting as it stands for the person, and the four fixed rules, apart. |
| `PUT /api/v1/settings/{key}` | Store the person's own value: `{"value": "light"}`. |
| `DELETE /api/v1/settings/{key}` | Remove the person's own value, so the default is back. |
| `GET /api/v1/secrets` | The names of the stored secrets, and the models that use each. |
| `PUT /api/v1/secrets/{name}` | Store a secret: `{"value": "..."}`. Stores over an earlier one. |
| `DELETE /api/v1/secrets/{name}` | Remove one. |
| `GET /api/v1/models` | The person's model registry, and the choices a form offers. |
| `POST /api/v1/models` | Add a model. The body is an entry, as in [models.md](models.md). |
| `PUT /api/v1/models/{name}` | Replace one entry. |
| `DELETE /api/v1/models/{name}` | Remove one. |
| `GET /api/v1/profile` | The profile's text, when it was set, and the most characters it may hold. |
| `PUT /api/v1/profile` | Replace the profile: `{"text": "..."}`. An empty text clears it. |

`docs/api/openapi.json` has every shape.

The packages underneath guard fixed rules and read no setting: the tenant store, the audit log, the model registry and the profile. This package reads the two values they need, `models.max_per_tenant` and `knowledge.profile_max_chars`, and passes them in. The `fixed rules` check would fail if one of those packages read a setting itself.

### Settings

`GET /api/v1/settings` answers with `settings` and `rules`.

A setting has the registry's own fields, `key`, `title`, `summary`, `lane`, `type`, `default`, `options`, `scope` and `description`, and three for this person. `title` and `summary`, since P11-04, are the setting's readable name and one short plain line on what it does ([settings.md](settings.md)); either is empty for a setting the registry gives none.

| Field | Meaning |
| --- | --- |
| `value` | The value in force: the person's own, or the default. Text, read as `type` says. |
| `overridden` | The value is the person's own. |
| `changeable` | The signed-in person may change it. This is `tenantsettings.MayChange` for the person: true when the scope is `tenant`, and false for `tenant-admin` and `install`. |

Every setting in the registry is listed, the ones a person may not change too, so a person can see what the install runs with. An `install` setting is listed with its default: there is nowhere yet to store an admin's change ([settings.md](settings.md)).

A change goes through `internal/tenantsettings`, which checks the scope and the value ([tenant-settings.md](tenant-settings.md)).

**The fixed rules are not settings.** `rules` lists the four with their words and nothing else: no value, no default, no `changeable`. A rule's key is never in `settings`. A `PUT` or a `DELETE` on a key under `rules.` is refused with 403 and the code `fixed_rule`, before the registry is read, and nothing is stored.

| Code | Status | Meaning |
| --- | --- | --- |
| `fixed_rule` | 403 | The key names a fixed rule. |
| `not_allowed` | 403 | The setting is the admin's to change. |
| `not_found` | 404 | No such setting. |
| `bad_value` | 400 | The value does not read as the setting's type, or is not one of its options. The message says what the setting takes and does not repeat what was sent. |

### Secrets

A secret is a provider key or a connector token in the person's vault ([secrets.md](secrets.md)).

**A value goes in and never comes out.** No route returns one. `GET /api/v1/secrets` returns names. The answer to a `PUT` is the name and the models that use it. A refusal never repeats the name or the value it was sent, in case a key was pasted where the name goes. The audit log holds the path of a call and never its body ([audit.md](audit.md)), so storing a key leaves the name in the log and not the value.

A name is 1 to 100 lower-case letters, digits, dots, dashes and underscores, such as `provider.example`. A value is text of 1 to 65,536 bytes.

`used_by` lists the models whose `key` is this name, so the screen can warn before a key in use is removed. Removing it is allowed all the same. The models that named it then show their key as missing.

| Code | Status | Meaning |
| --- | --- | --- |
| `bad_name` | 400 | Not a secret's name. |
| `bad_value` | 400 | Empty, too long, or not text. |
| `not_found` | 404 | Delete only: no secret of that name. |

### Models

`GET /api/v1/models` answers with `models`, and with `adapters`, `classes`, `capabilities` and `max`, which are the choices and the limit a form needs.

Each row of `models` holds:

| Field | Meaning |
| --- | --- |
| `entry` | The entry as the registry keeps it. Its `key` is the name of a secret and never the secret. |
| `key_present` | A secret of that name is stored. True for an entry that names no key. |
| `may_read_sensitive` | `Model.MayReadSensitive()`: the class is `local` or `trusted`. |
| `updated` | When the entry was last stored. |
| `problem` | Why a stored entry is refused today. Such a row has only its name, and can be replaced or removed. |

`POST` and `PUT` take an entry and run the registry's own `Check`, so everything [models.md](models.md) lists as refused is refused here, with the registry's reason as the message. That reason names the field and never repeats an endpoint, a key name or a certificate. `PUT` keeps the name in the address: a model is renamed by removing it and adding it again.

| Code | Status | Meaning |
| --- | --- | --- |
| `bad_model` | 400 | The entry is refused. The message says why. |
| `exists` | 409 | Add only: the name is taken. |
| `full` | 409 | Add only: the registry holds `models.max_per_tenant` models. |
| `not_found` | 404 | Replace and remove: no model of that name. |

The test tenant's model is in no registry (decision [0144](decisions/0144-the-test-tenants-model-is-in-no-registry.md)), so its list is empty until it adds one.

### Profile

The profile is one text ([knowledge-profile-and-map.md](knowledge-profile-and-map.md), decision [0180](decisions/0180-the-profile-is-one-text.md)). `PUT` trims it, makes its line ends plain and refuses one longer than `max_chars` with the code `too_long`. A text that is not plain text is refused with `bad_text`.

## The screens

`web/app/src/Settings.tsx` and `settings.css`. They are reached from the person's name at the foot of the sidebar, which is a link to `/settings`. Every server call they make is in `src/api.ts`, as for the rest of the app ([web.md](web.md)).

| Path | Screen |
| --- | --- |
| `/settings` | Since P10-18, the sidebar of sections with the search and What you changed; on a phone the list of sections. See "Sections, search and What you changed" below. From P10-16 it was the Settings home of grouped rows; until then it went to `/settings/profile`. |
| `/settings/profile` | Since P10-18 the Profile section: the person's name, which cannot be changed yet, and the profile's text with a count against its limit ("About you"), then Location's everyday row, "Agents may use my location", Admin access and the rest of Location behind Advanced. |
| `/settings/appearance` | Since P10-18 the Appearance section: the three theme tiles, then its rows. From P10-16 it went to `/settings`. |
| `/settings/chats`, `/approvals`, `/thinking`, `/memory`, `/tools`, `/schedules`, `/connections`, `/activity`, `/system` | Since P10-18, the other nine sections. Approvals keeps each tool's policy at its top (P7-02). |
| `/settings/changed` | Since P10-18, What you changed. |
| `/settings/models` | Keys and models, opened from Models and thinking. See below. |
| `/settings/general` | Since P10-18, goes to the section its anchor names (a key such as `#agents.time_zone`, an old heading such as `#scheduled-tasks`, or a section), and to `/settings` with none. Until then every setting of the registry on one long page: see "How General was drawn". |
| `/settings/connectors` | Since P7-04, each connector with its switch, its token, its tools and why it could not be reached, and a form to add a remote one. See [connectors.md](connectors.md). |
| `/settings/connectors/google` | Since P12-02, the Connectors screen with a Google section at its top: not set up and what the admin adds, Connect Google, connected as an account, Disconnect. Google sends the browser back to this address. See [google.md](google.md). |
| `/settings/approvals` | Since P7-02, each tool with the person's policy for it: always, ask or never. See [approvals.md](approvals.md). |
| `/settings/usage` | Since P11-02, what the person's model calls cost for a period against the monthly cap, by model, by chat and by kind of work. See [usage-report.md](usage-report.md). It took the place of the Spend placeholder. |
| `/settings/spend` | Goes to `/settings/usage`. |
| `/settings/operations` | Since P11-03, goes to the Operations page, `/operations`, which is wider than the settings column. See [operations.md](operations.md). Its twelve settings for a person (watch levels, windows and how much is listed) are drawn on General from the registry. |
| `/settings/web-search`, `/settings/styles`, `/settings/sharing`, `/settings/admin-access` | Web search (P7-08), Styles, Shared links and Admin access (P15-01), each described in its own part's doc. |
| `/settings/photos` | Since P9-06, Photo size: how large a photo goes to a local model and to a cloud model, five choices each, as two dropdowns in one card since decision 1016, with a third dropdown there for the quality. See [uploads.md](uploads.md). |
| any other `/settings/...` | Since P10-16, goes to `/settings`. Until then it went to `/settings/profile`. |

Until P10-16 the screens were tabs in a row under the title. From P10-16 they were reached from the home, and since P10-18 from the sidebar of sections.

### Sections, search and What you changed (P10-18)

The owner's ask of November 29, 2026: General scrolled forever, one page of about 15,000 pixels with thirty groups. He approved five mockups, kept as drafts in `design/screens/` (`SettingsMain.html`, `SettingsSearch.html`, `SettingsPhoneSections.html`, `SettingsPhoneSection.html`, `SettingsPhoneChanged.html`). Decision [0995](decisions/0995-settings-is-short-sections-with-everyday-rows-first-and-one-search.md) says why it is built as it is. The files:

| File | Holds |
| --- | --- |
| `settingsView.ts` | Since P10-18 also the sections and their groups, each setting's section (from its heading, so a new key under a known prefix lands with its neighbours, and a heading no section names lands in System and limits), its tier, what a section shows (`sectionView`), the line on a folded Advanced (`previewOf`), the search (`searchSettings`, `hitCounts`, `hitLine`, `marked`), What you changed (`changedSettings`, `changedCounts`, `changeOf`), where a screen's back arrow goes, and where an old General address goes (`generalTarget`). It still imports nothing. |
| `settingsHome.ts` | The routes (`sectionScreens`, `pageScreens`, `builtScreens`), the old addresses, the width from which `/` searches, the theme tiles and Sign out. |
| `Settings.tsx` | The sidebar (`Sidebar`), the routes, the search box and `/`, and the sections' own parts: the profile, the theme tiles, the tools' approvals and Location's access. It reads `GET /api/v1/settings` once and shares it with every section. |
| `SettingsSections.tsx` | A section (`SectionScreen`), the search results and What you changed. |
| `SettingRow.tsx` | One setting's row, as General drew it (P11-04), now with a crumb and a tag over the name, the search's words lit, and a choice of options picked in the row. |
| `settings-home.css`, `settings-sections.css` | The sidebar and the layout; the sections and the rows. Every colour is a token of both themes. |

**The sections**, in four groups:

| Group | Section | Its own parts and pages | Everyday |
| --- | --- | --- | --- |
| You | Profile | About you; Agents may use my location; Admin access | Use my location |
| You | Appearance | The three theme tiles; Menus, what the menus show and their order ([views.md](views.md), P15-04) | Ctrl+F finds in the chat; Recent chats in the side menu |
| Chats | Chats and styles | Styles; Shared links | Title chats automatically; Draw charts and diagrams; Dictation; Dictation language; Default style; While a reply has no words yet |
| Chats | Approvals | Each tool's policy | Approval wait |
| Chats | Models and thinking | Models and keys | Default model; and, when the photo-size lane lands, the two photo sizes |
| Chats | Memory and knowledge | Memory (its own page) | Remember from chats; Recall; Recall by meaning |
| Agents | Tools and research | (none) | Tools in chats; Pause every agent; Suggest research |
| Agents | Scheduled tasks | Your scheduled tasks (its own page) | Your time zone; Pause scheduled tasks; Budget for each scheduled run |
| Agents | Connectors and web search | Connectors; Web search | Weather home place; Weather units |
| Activity | Usage and operations | Usage; Operations (its own page) | Usage report period |
| Activity | System and limits | Set for the whole install; Fixed rules | (none) |

The old headings map to sections in `headingSections`: Location to Profile; Appearance and Side menu to Appearance; Chats, Finding past chats, What a model is sent, Long chats, Charts and diagrams, Dictation, Styles, Attached files, Artifacts, Shared links and While Keystone works to Chats and styles; Models, Auto and Photo size to Models and thinking; Knowledge store, Recall, Memory, Search by meaning, Projects and Wiki jobs to Memory and knowledge; Tools, Background tasks and sub-agents and Research to Tools and research; Scheduled tasks; Connectors, Web search and pages, Google and Weather to Connectors and web search; Usage and spending and Operations to Usage and operations. Every other heading, and every setting the person cannot change, is System and limits'.

**Everyday or Advanced.** A setting's tier is the registry's own: `"tier": "everyday"` in its lane file ([settings.md](settings.md)); left out it is advanced, and only a `tenant` setting may be everyday. The route gives it as `tier`. A section shows its everyday rows under "Everyday", then "Advanced · N settings" folded, with one line on what is inside: its headings, or the first settings' names when they are all under one. Opened, Advanced shows its rows under their headings and stays open until the section is left; the section is drawn afresh, folded, when it is opened again. A section with no everyday row shows its Advanced alone.

**All / Changed.** Each section with settings of the person's has the switch: Changed shows only the ones that differ from their defaults, Advanced included and open.

**System and limits** ends with "Set for the whole install", every setting the person cannot change as the same rows with no control, behind a button, and "Fixed rules", the four, each "Always on". Every other section ends with a line pointing there.

**The search** is at the top of the sidebar ("Search all settings"; on a computer `/` reaches it unless the person is typing in a box). Every word typed must be in a setting's name, short line, description, key, heading or section's name; Advanced settings and the install's are searched too, and the theme, which is Appearance's tiles, is not a result. The results take the place of the open screen: "N settings match “…”", one card of rows in the order of the sidebar, each with "Section › Heading" over its name and a tag for Advanced or "Set by the admin", the words lit in the soft accent, a short line from the description when a word was found only there, and its control in place: a switch flipped, a choice picked, anything else opened in the row. The sidebar counts the results of each section and fades a section that has none. Opening any screen ends the search; Escape or the clear button empties it.

**What you changed** (`/settings/changed`, reached from the banner under the search, "N settings changed from the defaults"): every setting of the person's own whose value differs from its default, in the order of the sections, each with where it lives, its name, the default struck through, an arrow, the value in the soft accent, and Reset. "Reset all N to the defaults" asks once, "Put all N settings back to the defaults?", then resets each with its own `DELETE`. The install's settings are not listed: only an admin changes them. The sidebar counts each section's changes.

**A computer and a phone.** A container query on the settings column, at 700 pixels: with room, the sidebar is a fluid column of 220 to 260 pixels, a plain list with no icons, beside the open section; it is no taller than what it lists and scrolls with the page, never a sticky full-height column. A page of its own (Models and keys and the like) lights its section and has "‹ Models and thinking" over it. With less room, and on a phone (760 pixels and under), the list of sections is the first screen, as rounded cards with an icon in the soft accent, the person's name beside Profile and the theme beside Appearance; a section opens alone with "‹ Settings" and a round search button above it. Text is 16 pixels and every tap target at least 44, and nothing scrolls sideways. The search box on a phone stays at the top while its results replace the list.

**Old addresses.** `/settings/general` goes to the section its anchor names, or to `/settings`; `/settings/appearance` is the Appearance section again; `/settings/spend` and `/settings/operations` go where they went.

### The home (P10-16, replaced by the sidebar in P10-18)

Since P10-16, after the owner's screenshot of a reference phone app's Settings (spec `docs/plan/SPEC-menus-and-settings.md`, section 5). The files are `Settings.tsx`, which draws it, `settingsHome.ts`, which holds its words and imports nothing, and `settings-home.css`.

**The groups**, top to bottom, each a rounded card of rows with its name above it in small capitals and a grey line under it:

| Group | Rows |
| --- | --- |
| Account | Profile (with the person's name as its value), Admin access |
| Appearance | Three tiles: Light, Dark, System |
| Chats | Models and keys, Styles, Approvals, Web search, Photo size (P9-06) |
| App | General, Connectors, Shared links (and Voice and dictation, between Connectors and Shared links, once a screen of that path is built: decision [0976](decisions/0976-the-homes-rows-are-data-held-to-the-routes-by-a-test.md)) |
| Activity | Usage, Operations |
| (none) | Sign out, in red |

A row is a line icon, its name, a value when it has one, and a chevron. It is a link to its screen; Operations' row goes to `/operations` (decision [0977](decisions/0977-the-operations-row-opens-its-own-page.md)).

**Narrow and wide** (decision [0975](decisions/0975-settings-is-a-home-of-grouped-rows-beside-the-screen-with-room.md)). The page draws the home and the screen side by side every time, and a container query on the settings column decides what shows:

- under 920 pixels of column, the home alone at `/settings`, and anywhere else the screen alone with "‹ Settings" above it, a link back to the home;
- at 920 or more, the home as a 300-pixel left column and the screen beside it, with no back arrow; the open screen's row is lit in the soft accent, and `/settings` shows a quiet line where a screen would be.

Every address under `/settings` keeps working, including deep links, which open their screen directly at any width. A screen opened from a row starts at its top.

**The Appearance tiles** (decision [0978](decisions/0978-the-theme-is-the-homes-tiles-drawn-from-each-themes-tokens.md)) are a `radiogroup` of three `radio` buttons. Each is a small window with two lines of text and a copper dot, drawn from that theme's own tokens (`--light-page`, `--dark-ink`, which the build writes beside the page's), so a Light tile is light on a dark page; System is the two split corner to corner. The chosen tile is outlined in `--accent` and its word is in `--accent`. A tile calls App's `chooseTheme`, as the theme switch did: see "The theme" below.

**Sign out** (decision [0979](decisions/0979-sign-out-is-the-homes-last-row-and-calls-apps-own-sign-out.md)) is a row of its own at the foot, in `--err`, with the sign-out icon. It calls `onSignOut`, which `App.tsx` gives as its own `leave`, the sign-out the sidebar's button calls.

### How much a screen says

One short line. The rest is behind an i that opens a small dialog of short points (`Info.tsx`, with `Section`'s `more`). A tool's description is never shown whole. `test/briefWords.test.ts` fails on a fixed explanation longer than 140 letters on any screen. Decision [1089](decisions/1089-a-screen-says-one-short-line-and-an-i-holds-the-rest.md).

### Models and keys

**Keys.** The stored names, each with the models that use it and a Remove button that asks once more. Below, a form with a name and a key. The key's field is a password field, it is emptied after every try, and the page keeps no copy: there is nothing to show again, because the server sends none back.

**Models.** One row for each. Since decision [1016](decisions/1016-a-models-row-in-plain-words-photo-size-as-two-dropdowns-and-the-sign-in-card.md), from the owner's canvas, the row is in plain words: the label, a small tag for where the model runs (Local in green, Cloud, or Cloud, trusted), one sentence that is true for its class and one on what it costs, with a line in the error colour when the key it names is not stored. Details, closed at first, opens the registry's facts under the row: the registry name ("Name in setup files"), the adapter, the provider's model name, the endpoint, the context size, the longest reply, the price, the thinking levels it takes and the key's state. Before it the row showed all of those at once, the class and the key as pills. Edit and Remove are on each row. A stored entry the registry refuses today is shown with the reason and can only be removed. [web.md](web.md) has the sentences, under "A model's row in plain words".

The form adds a model or changes one: name, label, adapter, class, endpoint, model name, key name, context window, output limit, the two prices and the capabilities. The adapters, classes and capabilities come from `GET /api/v1/models`, so the form offers what the server takes. The key name field suggests the stored names. Choosing the `fake` adapter hides the endpoint, the model name and the key, and fixes the class at `local`, as the registry requires. Each class has a sentence under it saying what it means for sensitive content. A refusal is the registry's own reason, shown above the lists.

The form does not show `ca_cert`, `cache_read` or `cache_write`. An edit keeps the values an entry already has. Paste JSON and the command line set them ([adding-a-model.md](../runbooks/adding-a-model.md)).

**Providers and abilities.** Both forms start with a list of providers from the server (`models.Providers`). In Add a key it gives the name the key is kept under; in the model form it fills in the adapter, the endpoint and the key's name. Something else leaves them to the person. Each ability has a line on what it means, and ticking `embedding` or `decision`, which stand alone, clears the others (decision [1088](decisions/1088-the-forms-offer-providers-by-name-and-the-abilities-check-themselves.md)).

**Paste JSON**, beside Add a model, takes one entry or several as JSON, says what it found and which names it would replace, and sends each through the form's own routes. One that is refused stays in the box with the reason (`web/app/src/ModelPaste.tsx` and `modelJson.ts`, decision [1087](decisions/1087-a-model-or-several-can-be-pasted-as-json.md)).

Since P13-02 the routes take `ca_cert` as PEM text only: `POST /api/v1/models`, and `PUT` with a path the entry does not already hold, answer 400 `bad_model`, because the adapter reads a path with the server's own rights, so any person could have named another person's file or a share on another host. A path is set from the command line, and an edit that sends back the path an entry holds is taken (decision [0490](decisions/0490-a-ca-cert-path-is-set-from-the-command-line-only.md), `internal/settingsapi/cacert.go`).

### How General was drawn

Since P10-18 there is no General screen: its rows are drawn by `SettingRow.tsx` (which was `GeneralSettings.tsx`) inside the sections, with the same words, controls and opened part, and its stylesheet is `settings-sections.css` (which was `settings-general.css`). What follows describes the row as P11-04 built it; the tools above the list and the two parts under it became the search, the sections' Changed switch and System and limits.

General was generated from `GET /api/v1/settings` and has no code for any one setting. Since P11-04 it is drawn for reading at a glance, on a phone first: each setting is a name, one short line and its value, and the long explanation is one tap away, in place. Decision [0560](decisions/0560-a-setting-is-a-name-a-short-line-and-a-value-and-opens-in-place.md) says why, and what the two other sketches lost on.

The screen is three files in `web/app/src/`:

| File | Holds |
| --- | --- |
| `settingsView.ts` | What the screen works out before it draws: a setting's name and short line, its heading, what a search finds, how a value reads, and what a row shows closed and open. It imports nothing, so its tests run in Node against the real `settings/*.json`. |
| `GeneralSettings.tsx` | The drawing, and the calls that keep a change. It takes every word it shows from `rowOf` and `moreOf` of the file above. Since P10-16 it names no setting: it leaves out the ones `onGeneral` in `settingsHome.ts` says the home holds, which is the theme. |
| `settings-general.css` | The rows, from the tokens. |

One row on General is not a setting: since P10-08 the Location group starts with "Agents may use my location" (`LocationAccess.tsx`), the person's policy for the tool `get_location`, Allowed, Ask first or Off, read from `GET /api/v1/tools` and kept with `PUT /api/v1/tools/get_location/policy` ([location.md](location.md)). `location.sweep_every`, the install's, goes under "The server", so the Location group holds only a person's own.

`SettingsParts.tsx` holds what every settings screen shares (how a refusal is said, how a screen reads what it shows, a section with its heading), which was in `Settings.tsx` until General got a file of its own.

**Above the list** are a search box, a select of the sections, and a Changed button with the number of settings that differ from their default. The search looks in names, short lines, keys (typed with dots and underscores, or with spaces) and headings, and every word typed must match. The three narrow the list together, a line says how many are left, and "Show all" clears them. Nothing takes the focus when the screen opens.

**The headings** are worked out from key prefixes by a list in `settingsView.ts`, not from the lane: `chats.context_` is under "What a model is sent", `knowledge.recall` under "Recall", `signin.` under "Signing in". The longest prefix that fits wins, the list's order is the screen's, and a key no prefix covers gets a heading made from its first word. Decision [0562](decisions/0562-headings-are-worked-out-from-key-prefixes-by-the-screen.md).

**A row, closed**, is one card row:

- the setting's `title`, and a small "Changed" mark when its value is the person's own and differs from the default;
- at the right, its value as plain text ("24h", "This month", "Off", "Empty"), and a chevron. A long text shows no value here;
- under them, its `summary`: one short plain line.

A setting the registry gives no title or summary still has a row: its name is made from its key, and its line is the first sentence of its description.

**A switch is the one control in a row.** A `bool` setting that is the person's is a switch at the right, and it is flipped where it is. Everything else is opened first.

**The whole row opens it.** The name is a button (`aria-expanded`, described by the short line) whose target is stretched over the row; the switch is a button of its own over it. Open, the row adds in place:

| Part | Shown |
| --- | --- |
| The explanation | The registry's `description`, whole. Left out when the description is the short line itself, as it is for thirteen settings whose description was already one short sentence, so the same sentence is not said twice. |
| The box | For a setting that is the person's and not a switch. See the table below. Under it, what it takes ("A whole number.") and "Saved." for a moment after a value is kept. |
| A value in full | For a setting that is not the person's, when the row cut its value short or left it out. |
| Who sets it | For a setting that is not the person's: the admin, for each person or for the whole install. |
| Default | The default as a value reads, and "Reset to default" when the value differs from it. |
| Key | The key in monospace, with a Copy button. This is the only place the key is shown. |

The box is chosen by `type` and `options` alone:

| The setting | The control | Kept when |
| --- | --- | --- |
| `bool` | A switch, in the row | It is clicked |
| has `options` | A select of the options, each read in plain words ("this_month" as "This month") | One is chosen |
| `int`, `float`, `duration` | A box of one line | The person presses Enter or leaves the box |
| `string` | A box of one line, or of several lines when the default or the value is longer than 60 characters | The same |

A change is one `PUT`, and a reset is one `DELETE`. The row then shows what the server answered. A refusal is shown in the row in the server's words.

So a setting added to the registry with the `tenant` scope has a row and a control the next time the screen is opened, with no change to the interface, under the heading its key's prefix has.

**On a phone** the tools wrap to two lines, a row is its name and value over its short line, and every box of the settings screens is 16px, so the browser does not zoom the page when one takes the focus. There is no overlay: nothing has to follow the keyboard.

Under the person's settings are two more parts. "Set for the whole install" holds every setting that is not the person's to change, as the same rows under the same headings with no control, behind a button until asked for; a search or a section shows the ones that match without it. "Fixed rules" holds the four rules, each marked "Always on", with no control.

### The theme

`appearance.theme` is a setting like any other. Since P10-16 it is chosen on the Settings home's Appearance tiles and has no row on General (decision [0978](decisions/0978-the-theme-is-the-homes-tiles-drawn-from-each-themes-tokens.md)); until then it had a row there, and the Appearance tab had the theme switch. The theme switch on the sign-in and setup pages, before anyone is signed in, changes only the browser's copy. Decision [0192](decisions/0192-the-theme-is-a-setting-once-chosen.md) says how the setting and the browser's own copy fit together:

- A choice made while signed in is worn at once, kept in the browser as before, and stored as the person's `appearance.theme`.
- At sign-in, the page reads the settings. A theme the person has stored replaces the browser's. A person who has stored none keeps what the browser has.
- Before sign-in the page wears the browser's copy, which `public/theme.js` applies before it paints.

### The content security policy

The screens have no inline script and no `style` attribute, and load nothing from another site. No package was added.

## The proof

The item's proof is "every overridable setting in the registry has a control". Because General is drawn from the route and from nothing else, the proof is a test of the route, `TestEveryOverridableSettingHasAControl` in `internal/settingsapi`, run by the `tests` check on every `verify`. On the real registry it shows that:

- every setting in the registry is in the route's answer, with the registry's type, default, lane, scope and description;
- every setting a person may change, by `tenantsettings.MayChange`, is marked `changeable`, has one of the five types the table above has a control for, and can be stored with each value its control offers and then reset, through the routes;
- every other setting is not marked `changeable`, and a write to it is refused;
- no fixed rule is in the list of settings, the four are listed apart word for word, and a write or a reset on a rule's key is refused;
- when it is done, nothing is stored.

Decision [0191](decisions/0191-the-general-screen-is-drawn-from-the-route.md) says why the proof is a test of the route and not a list kept by hand. The screen's side of it, that each `changeable` setting gets a row, was checked in a browser by comparing the rows on the page with the route's answer: 24 of 24 on November 25, 2026.

### The proof of P11-04

P11-04's proof is "every setting shows a short line of its own and its full explanation on request, at desktop and phone width, with nothing lost from the registry". It is in four places, three of them run on every `verify`:

- **The registry.** `TestEverySettingHasATitleAndASummary` in `settings`, and the `settings registry` check, run `settings.CheckWords` on the real registry: every setting has a title and a summary of the shape [settings.md](settings.md) gives.
- **The route.** `TestEveryOverridableSettingHasAControl` also shows that the route gives each setting the registry's title, summary and description.
- **The screen's reckoning.** `web/app/test/settingsView.test.ts` reads the real `settings/*.json` as the route does and shows, for every setting: its row's name is its title and its line is its summary, and the row does not carry the description; opened, it gives the description whole (or, when the description is its short line, does not say it again), its default and its key; it is in exactly one group of exactly one list, so nothing is unreachable; it is flipped in its row or has a box once opened if it is the person's, and neither if it is not; and the search finds it by its name, by the words of its short line and by its key. It also covers the headings, the Changed mark and filter, a setting with no title or summary, and how a value reads.
- **The screen itself**, in a browser, by comparing the page with the route's answer: 346 rows for 346 settings at 1280 pixels on November 27, 2026, each with its title and summary, none showing its description while closed and each showing it once opened; at 375 pixels the person's 146 rows were counted and a number of them opened and changed. After `reboot` was merged at 5f6d798, again at 375 pixels: 386 rows for the route's 386 settings, each with its title and summary, none showing its description closed, and each opened in turn by a script showing its description exactly once and its key. Nothing draws the page on every `verify`. The `settings at a glance` check holds the link between the tested file and the page instead: `GeneralSettings.tsx` must take its words from `rowOf` and `moreOf` and read no title, summary or description itself, must open a row in place with a button that says whether it is open, and must name no `autoFocus` and no `.focus(`; `settings-general.css` must set every box of the settings screens to 16px at phone width; and a fixed overlay may not be added without following `visualViewport`.

## Checked by

- `go test ./internal/settingsapi`.
  - `TestEveryOverridableSettingHasAControl` is the item's proof. See "The proof" below.
  - A person's override is theirs and not another person's. A value that does not fit, an unknown key and a fixed rule are refused, and a refusal does not repeat the value.
  - A secret is stored for the person and not for another, is listed by name, and its value is in no answer of any route.
  - A model is added, listed, replaced and removed. It says whether its key is stored, before and after the key arrives. A second model of the same name, one over the limit, a key pasted as a key name and a `local` class on an outside address are refused.
  - The profile is read, written, cleared, held to its limit, and is the person's own.
- The `no keys in output` check has a walk of its own for these routes, `tools/verify/settingsroutes.go`. It stores an invented value through `PUT /api/v1/secrets/{name}`, then calls the routes that could hand it back, and sends the value where it does not belong: as a secret's name, a model's key name and endpoint, a setting's value. The value must be in no answer, not in the server's log, and in no file of the data folder.
- The route walks in `tenant isolation`, `calls recorded` and `no keys in output` reach these routes with every other, because they read `app.Routes` ([tools.md](tools.md)).
- In a browser, as the test tenant, on a server started from this branch with a data folder of its own. The journal, interface 003, lists what was done there and what was not.
- Since P10-16: `web/app/test/settingsHome.test.ts`, in `npm test`: the four groups and their rows in the spec's order; Voice and dictation only once built; every row held to a route of `Settings.tsx` and every screen route to a row; every address that worked before still routed, `/settings/appearance` to the home; Operations to `/operations`; no tab row and no Appearance screen; the back arrow, hidden with room; every row's icon in `Icon.tsx`; the three tiles in order with exactly the chosen one lit, wired to App's `chooseTheme`, drawn from tokens that exist, outlined in `--accent`, with no colour written by hand; General without the theme; and Sign out last, red, calling App's `leave`. The journal, interface 018, lists what was looked at in a browser.
- Since P10-18: `go test ./settings` for the tier (`TestTier`: only everyday, advanced or none, everyday only for a person's own, a handful in all; `TestPhotoSizeTiers`: when the photo-size settings are in the registry and are a person's, the two edges are everyday and the quality advanced) and `go test ./internal/settingsapi` for the route's `tier`; `web/app/test/settingsSections.test.ts` against the real registry (the four groups and their sections, every page in one section, every setting in exactly one place, sections by heading, the everyday rows of each section pinned and at most eight, the photo-size settings landing in Models and thinking, the Advanced line, the search finding every setting by its name, a word of its description and its key, its order and counts, the lit words, the description's line, What you changed and a section's Changed switch, and old General addresses); `web/app/test/settingsHome.test.ts` rewritten for the routes, the sidebar, `/`, the back arrows, no sticky or full-height sidebar, the phone's sizes, the tiles and their tokens, Advanced folding afresh and Reset all asking first. The `settings at a glance` check runs all three test files and reads `SettingRow.tsx`, `SettingsSections.tsx` and `settings-sections.css`. The journal, interface 021, lists what was looked at in a browser.
- Since P11-04: `go test ./settings` for the titles and summaries, `npm test` in `web/app` for `settingsView.ts`, and the `settings at a glance` check in `tools/verify/settingsglance.go`, which runs both and reads the screen's source ([tools.md](tools.md)). "The proof of P11-04" above says what each shows. The journal, interface 010, lists what was looked at in a browser and what was not.

## Not built yet

- Setting the monthly cap from the browser: it is the admin's (`tenant-admin`), and Usage shows it since P11-02 ([usage-report.md](usage-report.md)). Approvals has its list since P7-02, and Connectors its screen since P7-04 ([connectors.md](connectors.md)); a connector's token is stored with `PUT /api/v1/secrets/{name}` as `connector.<name>`.
- A person's own passkeys. The password and the list of signed-in devices came with P2-07 ([signin.md](signin.md)).
- Changing the person's name, and a short name for the greeting.
- An admin: a role, a screen for the people on the install, and a way to change a `tenant-admin` or an `install` setting. Those settings are listed and cannot be changed from the browser.
- A default model picked from a list. `chats.default_model` on General is a text field for a model's registry name. A model added here can also be picked for one chat in the chat's composer, since P4-04's model picker ([web.md](web.md)).
- An address for one setting on General, so a link could open its row, and a way to open or close every row at once.
- Testing a key or a model from the screen. A wrong key is found when a chat uses the model.
- `ca_cert` and the cache prices in the model form.

## Provisional

- **The owner gate.** There is no settings mockup. `Admin.html` is a draft in the first round's colours and shows the admin's screens, not a person's. The cards, rows and pills follow it, the controls follow `Theme.html`, and the colours are the tokens. The tabs, the forms and every sentence on the screens were chosen without a mockup.
- **Who may change a model registry.** The owner's open question (`STATE.md`, models 003) is recommended as "the admin only". There is no admin role, so the routes and the screen let the signed-in person add, change and remove their own models, and mark one `trusted`. If the answer is the admin only, the three writing routes get a role check and the form goes to the admin's screen. The list stays.
- **Standing instructions.** `chats.context_system_text` has the `tenant` scope, so it has a control on General, as the owner's open question (chats 003) recommends. If the answer is the admin only, the setting's scope changes in `settings/chats.json` and the control goes with it, with no change here.
- **The profile goes to every model.** The screen says so in a sentence, as the open question (knowledge 004) recommends.
- **The look of General (P11-04).** The rows, the Changed mark, the tools above the list, the 34 headings and every title and summary were chosen without a mockup, and the owner has not yet seen them on his phone. Decision [0560](decisions/0560-a-setting-is-a-name-a-short-line-and-a-value-and-opens-in-place.md) records the three sketches and the choice.
- **The Settings home (P10-16)** waits on the owner's look on his phone. The groups' grey lines, the icons, the 920-pixel line between narrow and wide, and leaving out the reference app's close and info buttons (Settings is a page here, not a sheet) were chosen without a mockup.
- **The sections (P10-18)** were approved from the owner's mockups; what they left open is provisional: the section map and every setting's section, the twenty-four everyday settings, the 700-pixel line between the sidebar and the drill-down, the sidebar scrolling with the page, Location and Weather's places (Profile, and Connectors and web search), What you changed leaving out the theme, and `/` working only inside Settings. See the owner table in `STATE.md`.
- **Install settings are shown to every person.** A person sees the value of every setting, the admin's too, and none of them holds a secret. See "For the owner" in the journal.
