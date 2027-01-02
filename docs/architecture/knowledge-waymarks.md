# The Waymarks adapter

Folder: `internal/knowledge/waymarks`

This is the knowledge store adapter for Waymarks, the owner's own wiki product. It is an HTTP client of one Waymarks instance, and it is the adapter named `waymarks`. A tenant chooses it by setting `knowledge.adapter` to `waymarks`. Each tenant has an instance of their own.

It implements `knowledge.Store`, which is described in [knowledge.md](knowledge.md), and it passes the contract suite against a fake Waymarks and, since P12-01, against a real one: see "On a real Waymarks".

Decisions: [0090](decisions/0090-waymarks-three-tokens.md) for the three tokens and what each switches on, [0091](decisions/0091-waymarks-marker-is-a-hash-of-the-catalog.md) for the marker, [0092](decisions/0092-waymarks-labels-from-the-answer.md) for where a label comes from, and [0093](decisions/0093-waymarks-refusals.md) for what each refusal becomes. From P12-01: [1070](decisions/1070-tests-meet-a-real-waymarks-only-when-asked-to.md) for the tests on a real instance, [1071](decisions/1071-waymarks-is-connected-in-one-step-from-an-address-and-an-administrators-token.md) for connecting, [1072](decisions/1072-the-built-in-store-crosses-to-waymarks-as-sources.md) for the way across from the built-in store, [1073](decisions/1073-who-wrote-in-waymarks-is-read-from-its-own-audit-log.md) for the cutover's proof, and [1074](decisions/1074-the-waymarks-relevance-bar-stays-at-0.md) for relevance. The owner's steps are [docs/runbooks/waymarks-cutover.md](../runbooks/waymarks-cutover.md).

## Where the API came from

The adapter is written against Waymarks' own source, read on the owner's machine: its API doc, its route list, its handlers and its Go client. Nothing was copied from it but the shape of the calls. No call is guessed. P12-01 then held the reading against a running instance.

## Connecting in one step

Since P12-01 a person sets none of what follows by hand. On the Memory screen they give the address of their Waymarks and an administrator's token, once (`POST /api/v1/knowledge/waymarks/connect`, `internal/wikijobs/connect.go`, decision [1071](decisions/1071-waymarks-is-connected-in-one-step-from-an-address-and-an-administrators-token.md)):

1. Waymarks is asked who the token is. Nothing is saved until it answers that the token is an administrator's.
2. The address is saved, and Keystone makes `keystone-reader` (`*:read,search`), `keystone-intake` (`*:add_sources`) and, with an embedding model, `keystone-embedder` (`*:read,write_pages`), and keeps each one's token in the vault. With `jobs` set the four wiki jobs' agents are made too.
3. The catalog is read under the new reader, and only then is `knowledge.adapter` set to `waymarks`.

The pasted token is kept nowhere and is in no answer, log line or audit entry. It answers 400 `bad_token` or `bad_address`, 409 `not_admin`, and 502 `waymarks` when nothing answers as Waymarks does. What the built-in store holds is sent across after, by a step of its own ([knowledge-crossing.md](knowledge-crossing.md)). One case is not left as it was: a person already on one Waymarks who connects another, and whose second one fails part way, has the second one's address saved. Connecting again puts it right.

## A Waymarks of a person's own

It works as Google does: the admin turns it on once, on `/admin/waymarks`, and each person decides in Settings, Connectors or on the Memory screen (decision [1131](decisions/1131-the-admin-offers-waymarks-and-each-person-chooses.md)). The switch is the install's `knowledge.waymarks_for_everyone`, which ships off and holds without a restart. While it is on, `internal/knowledge/waymarks/keeper` runs a Waymarks for each person who chose one (P12-06, decision [1107](decisions/1107-keystone-runs-a-waymarks-for-each-person-who-has-no-memory.md)).

- **Choosing it** is **Use Waymarks**: `POST /api/v1/waymarks`. It answers when the person's instance runs and is connected, and only then is `knowledge.adapter` set to `waymarks`. When it fails, their memory is as it was. Setting `knowledge.adapter` to `waymarks` with no address does the same at the keeper's next look, and an admin who sets that as what each person starts with gives one to everyone who has not chosen.
- **Leaving it** is choosing another store. The instance stops at the next look and its folder is kept: chosen again, it is as it was.
- **Turned off by the admin**, every instance stops and nothing is deleted. Nobody's is read until it is on again.

- It looks at every person at the start and every `knowledge.waymarks_check_every`. For one who chose it, it makes the folder with `waymarks init`, starts `waymarks serve` on `127.0.0.1` and a port the system picks, and connects the person with the same step as above, `wikijobs.Runner.Connect`, the wiki jobs' agents included, since the person never sees the owner's token. The jobs stay off until they switch them on. One that ended is started again; one that keeps failing is tried less often, up to every ten minutes, and the log says why once.
- `data/waymarks/<tenant id>/` is Waymarks' own folder. `<tenant id>.json` beside it holds the address and whether Keystone is connected, and `<tenant id>.pid` the running process. The keeper gives Waymarks full paths: it starts in `data/waymarks`, where the server's own relative `data` would be another folder.
- The program is `knowledge.waymarks_program`, or the one named `waymarks` beside Keystone's own. It names what runs, so it is set on this computer only (decision 1021). With neither, nothing is made and the log says so.
- A person who gives another address has theirs stopped and nothing deleted.
- The instances end with the server. One left by a killed server is found by its pid file and its folder, and ended first. On Windows that last step is not built.

A person's backup holds their Waymarks, and a restore brings it back ([backup.md](backup.md)).

### Its own pages, inside Keystone

A person's Waymarks opens at `/waymarks/` on Keystone's own address, from any device that reaches Keystone, with no second sign-in (`internal/waymarksweb`, decision [1118](decisions/1118-a-persons-waymarks-opens-on-keystones-own-address.md)). The icon on the Memory row and Open Waymarks on the Memory screen lead there, and the arrow at the top of Waymarks leads back.

- **The pages** are Waymarks' built files, read from any instance that runs. They are the same for everyone and hold nothing, so like Keystone's own page they need no session. Keystone fills in three tags the page has for this: where it is, where its calls go, and the way out. A Waymarks from before those tags is not opened, and the page says so.
- **The calls** are `/api/v1/waymarks/v1/...`, routes like any other: signed in, recorded before they run, part of the Memory view. Each goes to the instance of the person signed in and to no other, with its owner's token from their vault. The browser never has the token, and Waymarks never has Keystone's cookie. Only Waymarks' `/v1/` is reachable, not its MCP door or its metrics.
- **What comes back** is JSON, a stream or a download. Anything else is made a download, with a policy that runs nothing, so a file kept in Waymarks never opens as a page on Keystone's address. A redirect, a cookie and a 401 are not passed on.
- `GET /api/v1/waymarks` says whether it is `offered`, whether the person is `using` Waymarks, and where it opens, or nothing when Keystone runs none for them.

A person on a Waymarks of their own opens it at its own address, as before.

## What a tenant sets

| Setting | Default | What it is |
| --- | --- | --- |
| `knowledge.waymarks_address` | empty | Where the instance is, such as `http://127.0.0.1:7878`. `http` or `https`, a host, and maybe a path the instance is served under. A name, a password, a `?` or a `#` in it is refused. |
| `knowledge.waymarks_web_address` | empty | Where the small icon at the end of the sidebar's Memory row opens Waymarks' own page in the browser, such as `https://waymarks.example.com`. Empty opens the one Keystone runs for the person inside Keystone, or else uses `knowledge.waymarks_address`. Only the interface reads it (`web/app/src/waymarksLink.ts`), and only an http or https address with no name or password is linked. The person signs in to Waymarks on its own page; Keystone hands it no sign-in. The one Keystone runs needs none. |
| `knowledge.waymarks_timeout` | `5s` | How long one request may take, from `100ms` to `2m`. |
| `knowledge.waymarks_token_check_every` | `5m` | How long an answer on whether Waymarks knows Keystone's tokens stands, from `0s` to `24h` ([wiki-jobs.md](wiki-jobs.md), decision 1018). |
| `knowledge.waymarks_search_max_results` | 20 | The limit of a search that names none, from 1 to 100. Waymarks allows 100 at most. |
| `knowledge.waymarks_search_any_words` | 12 | The most words of a search that are also searched one by one, from 0 to 32. At 0 a search is Waymarks' own, which wants every word. See "A search by words". |
| `knowledge.waymarks_vectors_needed_max` | 100 | The limit of a list of pages needing a vector that names none, from 1 to 1000. For the whole install. |
| `knowledge.waymarks_reply_max_mb` | 32 | The largest answer the adapter reads. For the whole install. |

The settings are read once, when the store is opened.

## The tokens

The tokens are secrets in the tenant's vault, read by name through `Store.Secrets()` when the store is opened. They are never in a setting, never in the environment, and never in the address.

| Secret | Role | The grant it needs in Waymarks | What it switches on |
| --- | --- | --- | --- |
| `knowledge.waymarks.reader` | Chat and sub-agents | Read and search | The store itself, and `CatalogMarker`. Without it the store does not open. |
| `knowledge.waymarks.intake` | The memory pass | Add sources. It reads nothing. | `AddSource` |
| `knowledge.waymarks.embedder` | The embedding job | Read and write pages | `PageVectors` and `VectorSearch` |

Store one with the tenant command, which reads the value from standard input:

    go run ./tools/tenant secret set <tenant-id> knowledge.waymarks.reader

Each call goes out under the token of its role and no other. A test reads the fake's record of who called what.

## A search by words

Waymarks finds only what holds every word of a search, and reads the last word also as the start of a longer one. A knowledge store finds what holds any word (`knowledge.Query`), which recall depends on: a message is a sentence, and no page holds every word of it. Decision [1008](decisions/1008-a-waymarks-search-finds-what-holds-any-word.md) puts that right in the adapter, `internal/knowledge/waymarks/anyword.go`.

- A search of one word is one call.
- A search of more is asked of Waymarks once whole and once for each of its first words, up to `knowledge.waymarks_search_any_words`, side by side. What any of them finds is one result.
- A result's score is the sum of its scores for each word alone, which is what Waymarks would give a search for any of the words. A result the whole search found keeps that score when it is the higher.
- The results are best first, a tie by kind and then id, cut to the limit.
- An error of any call is the search's error.

Each word alone is matched as the start of a longer word too, so `ticket` finds `tickets`. Waymarks does not stem.

A search by vector goes out under the reader. It is offered only when the embedder token is there, because an instance nobody pushes vectors to has none to search.

A sensitive space is reached only by a token whose grant names it. That is Waymarks' rule. A sensitive space the reader's grant does not name is not in the store as Keystone sees it: its pages are not listed, not found by a search, and a read of one by id is `ErrNotFound`.

## The calls

All under `/v1`, with `Authorization: Bearer <token>`. Every answer is `{"data": ...}`, with `"sensitive": true` and the header `Waymarks-Sensitive: true` when anything in it came from a sensitive space.

| Here | The call | Token |
| --- | --- | --- |
| `Catalog` | `GET /catalog`. The kind is the page property `kind`. | reader |
| `Search` with words | `GET /search?q=&space=&limit=`, once for the whole query and once for each of its first words | reader |
| `Search` with a vector | `POST /search/hybrid` with `q`, `vector`, `model`, `space` and `limit` | reader |
| `ReadPage` | `GET /pages/{id}`. The revision is `rev`, and the citations are `sources`. A deleted page is not found. | reader |
| `ReadSource` | `GET /sources/{id}/text`, which answers with the record and the text together. An erased source is not found. | reader |
| `AddSource` | `POST /sources` as `multipart/form-data`: the fields, then the file. | intake |
| `CatalogMarker` | `GET /catalog` and `GET /spaces`, hashed. | reader |
| `VectorsNeeded` | `GET /vectors/needed?limit=` | embedder |
| `PutVector` | `PUT /pages/{id}/vector` with `rev`, `model` and `vector` | embedder |
| labels | `GET /spaces`, only when an answer over several spaces is marked sensitive | the token of the call it labels |

An id is Waymarks' own number as text. Pages and sources are numbered apart, so a page and a source may share a number. Only a plain number is ever put into an address.

`AddSource` turns the facts into a Markdown list, one fact to a line. The list is sent as the source's text and as its file, `facts.md`. The intake token cannot read, so the source returned is the record Waymarks answered with and the text that was sent.

Opening a store makes no call. The first call to the instance is the first call a caller makes.

## Labels

A label is never kept between calls.

- **One page, one source, a new source.** The answer is about one space, and Waymarks marks it when that space is sensitive. The label is that mark, read in the same answer as the content.
- **The catalog, a search, the pages needing a vector.** The answer covers several spaces. With no mark, nothing in it is from a sensitive space, and every label is normal. With the mark, the adapter reads the list of spaces and labels each item by its space. It reads the list after the content. If a space is made sensitive between the two, its content reads as sensitive.
- A space the list does not hold reads as sensitive, and so does a label that is not the word `normal`.

## When Waymarks cannot be reached

Every call answers `knowledge.ErrUnavailable`, inside the timeout, when:

- nothing listens at the address, or the connection fails;
- no answer comes inside `knowledge.waymarks_timeout`;
- the answer is a redirect. None is followed, so a token is never sent on to another address;
- the answer is not Waymarks' JSON, has no `data`, or is larger than `knowledge.waymarks_reply_max_mb`;
- Waymarks refuses the token (401), or answers with a fault (500);
- Waymarks refuses a call that names no page or source (403).

Opening the store also answers `ErrUnavailable`, naming what is missing, when the address is empty or malformed or the tenant has no reader token.

When the caller's own context is done, the call returns the context's error.

The adapter retries nothing and remembers no failure. The next call tries the instance again, so a store that comes back is used at once.

No error holds a token. The address and the request are left out of an error, and anything the instance sends back is searched for the three tokens before it is put into one.

Other refusals:

| Waymarks answers | Here |
| --- | --- |
| 400 `invalid`, 413 `too_large` | `ErrInvalid`. This includes a vector of a model or a size the instance is not set up for, and any vector call on an instance that takes none. |
| 409 `stale` | `ErrStale` |
| 404, or 410 `erased`, for a page or a source | `ErrNotFound` |
| 403 for a page or a source | `ErrNotFound`: it is in a space the token does not reach |
| 403 for a search that names a space | No hits, and no error |

## Checked by

`go test ./internal/knowledge/waymarks`. The tests talk only to a fake Waymarks on this machine, served by `httptest` from `fake_test.go`. The fake answers the nine calls above as Waymarks' source says the real one does: the same addresses, JSON, grant checks, sensitive mark and errors, a refusal of an unknown field, and the page of its own rules a fresh instance holds.

- The contract suite passes with all three tokens, with every capability Waymarks has on, and no check skipped but those for calls it does not offer (`remove source`, `write page`, `set label`). It passes again with the reader and intake tokens, and with the reader alone.
- An instance that is down, one that never answers, and seven kinds of answer that are not Waymarks each give `ErrUnavailable` on every call. A redirect is not followed.
- No error holds a token, even when the instance echoes one.
- Each call goes out under the token of its role.
- A sensitive space the grant does not name is not listed, found or read.
- Every option of `knowledge.adapter` opens. This test moved here from `internal/knowledge/builtin`, because this package's tests are the first to have every adapter in their build.

`verify` lists the folder in `networkAllowed`, since it imports `net/http`.

## On a real Waymarks

On December 20, 2026 the same tests ran against a real Waymarks, built from its source on this machine and holding invented data only (decision [1070](decisions/1070-tests-meet-a-real-waymarks-only-when-asked-to.md)). They skip unless they are asked for:

    KEYSTONE_WAYMARKS_BIN=<a waymarks binary> go test -count=1 ./internal/knowledge/waymarks ./internal/wikijobs

starts a throwaway instance for each test. For the wiki jobs, the connecting, the way across and the cutover's proof a standing test instance can be named instead, with `KEYSTONE_WAYMARKS_ADDRESS` and `KEYSTONE_WAYMARKS_ADMIN_TOKEN_FILE`. Never name an instance that holds anything real: the tests write in it.

What passed there: the contract suite with all three tokens, with two, and with the reader alone; the token of each call; a sensitive space the grant does not name; each refusal; a search by any word; the marker; the one-step setup, a round of every wiki job and a revoked token put right; connecting in one step; the way across; and who wrote.

What it found:

- **The adapter misread nothing.** No line of it was changed to make a check pass.
- **Two fakes were wrong.** Waymarks refuses a space whose name is not lower-case letters, digits and hyphens (`Kitchen Notes`), and the adapter's fake took any name. Waymarks makes a space it does not hold yet, as a normal one, on the first source for it, and the wiki jobs' fake refused it. Both are put right, with a test that runs on the fake and on the real one.
- **Keystone lets a group have a name Waymarks refuses.** A fact for such a group is refused as `ErrInvalid`. The way across holds its pages back and says so.
- **Scores.** See [1074](decisions/1074-the-waymarks-relevance-bar-stays-at-0.md): a word few pages hold scores above 1, and a word half of them hold about 0.000002, so the bar stays at 0.

## Not proven yet

- **The owner's own Waymarks at the cutover.** It waits on his administrator's token and his word to switch off the older Keystone's wiki writes. `tenant waymarks writers` is the check he runs.
- **Vectors at size.** The contract's vector checks ran on a real instance with a handful of pages.
- **Waymarks' newer versions.** What ran is the source as it stood on December 20, 2026.

## Not here

- A turn opens the store for the person map and for recall. The `recall` and `sensitive content` checks in `verify` run turns against a small fake Waymarks of their own, in `tools/verify/waymarksfake.go`. The memory pass (P6-06) is the next caller.
- Roles in the interface. The adapter picks the token by the call. A caller that must not add sources is handed a store opened for a tenant with no intake token, or checks the flag. Chat gets the whole store, and recall and the lookups only read (decision [0213](decisions/0213-the-lookups-are-plain-values.md)).
- A wider search than 100 hits, and paging through a search. The interface has no call for either.
- The upkeep jobs' tokens (P8-06). Each job has its own token and writes pages, which the interface has no call for yet.
  - Built in P8-06 ([wiki-jobs.md](wiki-jobs.md)): each of the four jobs has its own token, `knowledge.waymarks.compile`, `.lint`, `.upkeep` and `.fix_issues`, and calls Waymarks itself, not through this adapter, with the agent kit's grant for the job. A job writes pages through Waymarks batches under its token, from its answer. It reads the address, timeout and largest answer from this adapter's settings.

## Since P6-08: the embedder at work

Keystone's refresh ([embeddings.md](embeddings.md)) is the embedding client Waymarks expects: it asks `GET /v1/vectors/needed` under the embedder token, reads each page under the reader, makes the vector with the person's embedding model, and pushes it with `PUT /v1/pages/{id}/vector` under the embedder, for the revision it read. `VectorsNeeded` now takes the model's name and does not send it: the instance knows its one model, counts a vector of any other as none, and refuses one of another model or size when it is pushed (`ErrInvalid`), which stops the refresh with a note. The name pushed is the entry's `provider_model`, so the owner sets `search.embedding_model` in his instance to that name. Recall searches by meaning with `POST /v1/search/hybrid` and the vector alone; Waymarks scores those hits by their place, so `knowledge.recall_meaning_min_score_waymarks` ships at 0 and the nearest pages always join (decision [0411](decisions/0411-words-and-meaning-are-merged-by-weighted-reciprocal-rank.md)). The `embeddings` check runs it against vector routes added to the verify fake Waymarks. The owner's instance has been called since December 3, 2026 (journal knowledge 011): eleven pages got their vectors in one refresh, and a search by meaning answered.

**A revoked token stops all three roles at once when they share a principal.** Revoking a principal's token in Waymarks revokes every token of that principal. The owner's reader and intake secrets once held tokens of one principal, so one revoke ended recall and the memory pass together, and the refresh too, since it reads each page under the reader. Each role now has a principal of its own with the least grant: `keystone-reader` with `*:read,search`, `keystone-intake` with `*:add_sources`, `keystone-embedder` with `*:read,write_pages`. In Keystone's log the sign is "Waymarks refused the token"; in Waymarks' audit log it is calls by `anonymous` refused with 401. Since decision [1018](decisions/1018-keystone-asks-waymarks-whether-it-knows-its-tokens-and-the-setup-replaces-a-refused-one.md) the home screen and the Scheduled screen say so, Connect Waymarks issues a new token for each one refused, and makes the reader and the intake with those grants ([wiki-jobs.md](wiki-jobs.md)).
