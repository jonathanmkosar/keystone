# Inside Keystone

One folder per part. Each lane owns its own folders, listed in `docs/plan/PARALLEL.md`, so several agents can work at once.

| Folder | Lane | Holds |
| --- | --- | --- |
| `project` | core | Helpers for the project scripts in `tools/` |
| `tenant` | core | The tenant registry, each tenant's database and folders, and the migrations |
| `signin` | core | Passwords, passkeys and sessions, kept in each tenant's database |
| `secrets` | core | Each tenant's `secrets.bin`, and the keepers of the install master key |
| `audit` | core | The append-only audit log and the wrapper that records every API call |
| `tenantsettings` | core | A tenant's own values over the registry's defaults |
| `installsettings` | core | The install's own setting values and person defaults in `keystone.json`, handed to the registry at start and on each change (P15-03) |
| `api` | core | The API shell: what a route is, the session cookie, errors, server-sent events and the OpenAPI document |
| `app` | core | The one list of every route Keystone serves. A lane that brings routes adds them here |
| `seam` | models | Keystone's own format for a model call, and the `Provider` interface |
| `adapters/fake` | models | The scripted model used by the tests and `verify` |
| `chat` | chats | Chats, messages as a tree of branches, and search |
| `knowledge` | knowledge | The knowledge store interface, the `none` adapter and the contract suite |
| `knowledge/builtin` | knowledge | The built-in knowledge store, kept in the tenant's own database |
| `models` | models | Each tenant's model registry, and the classes fixed rule 3 reads |
| `adapters` | models | Turns a registry entry into a provider, with its key from the vault |
| `adapters/anthropic` | models | The adapter for the Anthropic Messages API, and for gateways that speak it |
| `testtenant` | core | Loads the invented test tenant from `fixtures/test-tenant` |
| `budget` | models | Counts a call's tokens and refuses one that cannot fit the model's window |
| `adapters/responses` | models | The adapter for the OpenAI Responses API, over HTTP with the standard library |
| `knowledge/waymarks` | knowledge | The Waymarks adapter: a client of one Waymarks instance for each tenant |
| `adapters/chatcompletions` | models | The adapter for OpenRouter, LiteLLM, Ollama and the Mac mini gateway |
| `turn` | chats | Runs a turn: the message, the model call, the stream, stop and restart |
| `knowledge/personmap` | knowledge | The person's profile and the map of their knowledge store, in the two versions fixed rule 3 needs |
| `contextbuild` | chats | Builds what one model call carries, under the model's window, and records every part of it |
| `routing` | models | Which models a call may go to: task rules, the privacy filter and the fallback chain |
| `usage` | models | A record for each model call, a month's sums, and the monthly spend cap |
| `decision` | models | Decision calls (P14-02): which decision model a call may go to, through routing's guard, and the call made with its audit entries and usage record (a guard of fixed rule 3) |
| `adapters/systemone` | models | The adapter for Ollama's decision API, `POST /v1/systemone` |
| `router` | models | The model router (P14-03): the ladder, the four rules, the verdict and the reason line for a message on Auto; only narrows what routing allows (a guard of fixed rule 3) |
| `usagereport` | core | A period's usage records summed by model, by chat and by kind of work against the cap, and its route |
| `operations` | core | Operations and Monitor: tasks, schedules, model health, recent traces and limits with their trends, the snapshots behind them and the sampler, and its two routes |
| `settingsapi` | interface | The routes behind the settings screens: settings, secret names, the model registry and the profile |
| `tools` | agents | The tool registry and the one place a tool runs; `tools/approval`, the test for fixed rule 2; `tools/builtin`, the tools that come with Keystone |
| `tools/web` | agents | `web_search` with Tavily and `web_fetch` of public pages, numbered sources, and results marked as outside content |
| `mcp` | agents | A Model Context Protocol client, standard library only: initialize, list tools and call one, over stdio and the streamable HTTP transport; `mcp/mcptest`, a test server for tests and verify |
| `connectors` | agents | Each person's connectors, what a turn is offered from them by name until loaded, the pool of sessions, the address and command rules, and the routes |
| `sharedconnectors` | agents | The admin's connectors (P7-10), for everyone or one person, in `data/admin/connectors.db` with their tokens in the install vault. Reaches no server and no person's record: a person's connector rules and the names people use are functions its caller gives |
| `sharedservice` | agents | A service the whole install shares, kept in bounds (P7-10): limits a minute, hour, day and month with a reserve, P7-06's five states and soft tests generalized, and the ledger in `data/admin/services.db`. Reads no setting |
| `weather` | agents | The weather connector's sources and words (P7-11): Open-Meteo and the National Weather Service as an ordered list P7-12's keyed sources join, one answer shape with its attribution, the install's cache, and the tools' definitions and arguments. Reads no setting and no person's record |
| `weather/weathertest` | agents | A stand-in for the weather sources, served on this machine for tests and verify only |
| `google` | agents | The Google OAuth client (PKCE, refresh, revoke) and the Gmail and Calendar tools as plain data and functions, for the built-in connectors; `google/googletest`, a stand-in Google for tests and verify |
| `knowledge/recall` | knowledge | Recall on every message, the three knowledge lookups, and the sensitive mark a chat keeps |
| `backup` | core | The sealed file one tenant's backup is written to: the passphrase's key, chunks a cut or changed file cannot pass, and names that cannot leave the folder |
| `compact` | chats | When a long chat's oldest turns are summarised and which, the summary request, the stored summaries, and whether one may go to a call |
| `knowledge/memory` | knowledge | The memory pass: the request for an exchange's durable facts, reading the answer, where the facts may land, the queue of passes, the incognito flag and the memory reserve |
| `knowledge/memory` (`forget.go`, `incognito.go`) | knowledge | The memory screens (P6-07): what the memory pass added, correcting and forgetting a fact by replacing its source, the profile line that follows, and when a person left an incognito chat |
| `embedding` | knowledge | Embeddings (P6-08): which embedding model makes a person's vectors, which pages and queries may reach it (a guard of fixed rule 3), the refresh of missing and stale page vectors, the embedding reserve and the refresh's state |
| `inspector` | chats | The turn inspector's calls and totals from a turn's records, and what a person takes out of a chat's next turn |
| `debugfile` | chats | A chat's debug file: the rows of every table that belongs to the chat and to the chats its tasks worked in, scrubbed of keys, as one JSON file for its own person to save, and the route that serves it |
| `jobs` | agents | Background tasks: rounds of turns in a chat of their own, resumed after a restart, with a budget, the task routes, `start_background_task`, and the note of the result |
| `recap` | chats | Each chat's recap (a summary, its topics and decisions): the request and the answer, when a chat is due, keeping and searching recaps, and fixed rule 3's answer for past chats |
| `schedules` | agents | Scheduled tasks: schedules in the person's time zone, the scheduler that starts each run as a background task in a chat of its own, a missed run once, the pause switch, and the schedule routes |
| `unattended` | agents | Unattended spend: the registry of runs (task, scheduled run, sub-agent) with their budgets, the budget gate, the hook that lets a refused call go on to a local model with a notice or ends it, the switch that pauses every agent and schedule, and its routes |
| `wikijobs` | agents | Wiki upkeep jobs: the agent kit's compile, lint, upkeep and fix-issues jobs and the built-in store's compile job, each a schedule it owns made from settings; their read tools in a run's chat under the job's own token, the gate that keeps a run to local or trusted models, and the writes of a run's answer through the job's grant. `wikijobs/scope` is its guard, and reads no setting |
| `share` | interface | Share links (P10-04): a link's token and its hash, finding a link's one tenant from the token, the refusals (revoked, expired, held, incognito), and what a link shows of its one chat; a guard of fixed rules 1 and 3 that reads no setting |
| `shareapi` | interface | The share routes: making, listing and turning off links, and the two door routes that show a link's chat and its images without a session, each call written in the link's tenant's audit log without the token |
| `subagents` | agents | Sub-agents: `run_subagents`, one turn of a chat of its own for each, registered as an unattended run with its budget, the supervisor that runs them a few at a time and gathers their results, the pause switch, the routes the lanes read. `subagents/carry` is its guard of fixed rules 2 and 3, and reads no setting |
| `research` | agents | Research mode: a question becomes a plan (a turn of the task's own chat), a sub-agent for each part that searches and reads, and a report with numbered citations, saved as a Markdown artifact with a note in the chat that asked, within one budget split between its runs. `research/cite` is the check on citations: a number that names no source a part's recorded web result returned is taken out. It reads no setting |
| `tools/browser` | agents | Browser use (P10-03): a Chromium-family browser on the machine, headless, driven over its DevTools pipe with an empty profile in the person's folder, one per person; every request it makes decided by Keystone; the six browser tools and the screenshot route. `tools/browser/guard` is its guard of fixed rule 2, and reads no setting |
| `isolationdrill` | core | The tenant isolation drill (P13-02): a second person, signed in, tries every route, tool, job and agent with the first person's ids; marker words find a leak, hashes of the first person's folder and database find a change. Run by its test and the `isolation drill` check, never by the server |
| `imported` | chats | The record of what was brought in from another app's database (P12-03): the source ids that are here already, the mark an imported chat wears, and the model named for an imported reply |
| `importer` | chats | The import from New Keystone: reads a whole copy of its database read-only, plans what its turns and routines become, and writes one tenant's chats and paused schedules, with a dry run and a report that hold no word of a message; `importertest` makes its test sources and holds its proof |
| `visuals` | interface | Inline visuals (P9-04): the page a diagram of a reply is drawn in, the same for every diagram, a page of no origin under the artifact sandbox's policy with its one script named by its digest; and the route that keeps a reply's diagram as a Mermaid artifact of its chat. Reads no setting |
| `loadtest` | core | The load test (P13-03): years of invented chats written by a fast path a test proves against the real handler, the times a person waits on measured on the real server in memory and held to budgets in `settings/loadtest.json`, the sizes on disk, and Operations' figures set beside the test's own counts. Run by `go run ./tools/loadtest`, its tests and the `load test` check, never by the server |
| `adminview` | core | The only code the admin routes use to read another person (P15-01): numbers and settings, never content. Asks for the admin mark itself, and writes each read in that person's audit log, as `admin:<id>`, before it is made. Its imports are held by the `admin isolation` check |
| `adminapi` | core | The admin routes (P15-01): the step-up by password or passkey, closing it, and the people list, behind the shell's admin door. Given an `adminview.View` and never the install; does not import `internal/tenant` |
| `atrest` | core | Encryption at rest (P15-06): a person's keys from their data key's subkey, files sealed whole in AES-256-GCM chunks, keyed names, and the SQLite VFS that seals a database and its journal page by page and keeps a second process out. Knows nothing about tenants' folders: `internal/tenant` decides what is sealed and when. Reads no setting |
| `adminview` | core | The only code the admin routes use to read a person (P15-01): numbers and settings, never content. Asks that the admin account is there now, and writes each read in that person's audit log, as `admin:<id>` with the account's name, before it is made. Its imports are held by the `admin isolation` check |
| `adminapi` | core | The admin account's routes (P15-01): sign-in at its own door, the session, its passkeys, and the people list, behind the shell's admin door. Given an `adminview.View` and never the install; does not import `internal/tenant` |
| `adminaccount` | core | The admin accounts, in their own database, `data/admin/admin.db` (P15-01): accounts, passwords, passkeys, `ksa_` sessions with `admin.session_for` and `admin.idle_for`, and the admin audit log. Made and removed by `tools/admin` alone |
| `access` | core | Sign-in through Cloudflare Access (P2-06): checks the signed token Access puts on a request (RS256 signature against the team's public keys, fetched and kept; issuer, audience tag, expiry) and returns its email. Reads no setting and no store; `accesstest` is a stand-in team for tests and `verify` |
