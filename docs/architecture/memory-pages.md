# A person's own pages, and bringing memory in

Files: `internal/knowledge/memory/pages.go`, `internal/turn/memorypages.go`, `tools/tenant/pages.go`, `web/app/src` (`Memory.tsx`, `memoryPages.ts`, `memoryCalls.ts`, `memory.css`); the store's side is `WritePage` and `RemovePage` in `internal/knowledge`

A person can keep pages in their knowledge store by hand: write one, change one, remove one, and bring in a whole folder of them, such as the memory another assistant exported. The Memory screen shows the store as groups of pages. This is P6-09. Decision [1033](decisions/1033-a-persons-own-pages-are-pages-of-the-store-and-an-exports-folders-are-its-spaces.md) says what was weighed. What the memory pass keeps from chats, and correcting and forgetting it, is in [memory-screens.md](memory-screens.md).

A copy of the whole memory, with the facts and sealed, is on [memory-copy.md](memory-copy.md).

## A page

A page of the person's own is a page of the store like any other: a space, a path, a title, a kind and a body of Markdown ([knowledge.md](knowledge.md)). So recall finds it with each message, the map of the store lists it, and it is embedded when embeddings are on, with nothing new built for any of that.

**The opening line.** A page that opens with a paragraph of plain words has an opening line: `knowledge.Lead`. It is what a list shows under the title. A page that opens with a heading, a list, a table, a quotation or code has none. `knowledge.SplitLead` and `JoinLead` take it off and put it back, so a screen can show it apart from the rest. It is part of the body, not a field of its own, so any store's pages have one and it is found by search with the rest.

**When it changed.** `knowledge.Entry` and `knowledge.Page` carry `Updated`, the time of the page's last change, when the store says. The built-in store does. Waymarks' pages leave it empty.

## The store's side

`knowledge.Capabilities` has a sixth flag, `WritePage`, and `knowledge.Store` two calls:

- `WritePage(ctx, NewPage)` adds a page, or replaces the page at that space and path, which keeps its id. Its revision moves on only when its title, kind, body or cited sources changed.
- `RemovePage(ctx, id)` takes a page out for good. The sources it cited stay.

The built-in store has them. `none` and Waymarks answer `ErrNotSupported`: a Waymarks page is written by Waymarks' own jobs, and Keystone's token may only read pages and add sources. The contract suite's `write page` check proves a store that has the flag: six bad pages are refused, a written page is read, listed with its opening line and found by its words, the same page again changes nothing, a changed one keeps its id, and a removed one is gone while its source stays.

## Routes

| Route | Does |
| --- | --- |
| `GET /memory` | As before, and each page now has `summary` and `updated`; `store.can_write_pages` says whether the rest of this table is offered. |
| `GET /memory/pages/{id}` | One page whole: its title, `summary` (the opening line), `body` (the rest), its space and whether that is sensitive, when it changed, how many sources it cites, and `can_change`. |
| `POST /memory/pages` | A new page in `space`, from `title`, `summary` and `body`. Its path is the title's slug: lower-case words joined by hyphens. Its kind follows the space: `you`, `topic`, `area` or `person` in the four known groups, none elsewhere. 201. |
| `PUT /memory/pages/{id}` | Replaces the title, opening line and body. The space, path, kind and cited sources stay. |
| `POST /memory/pages/{id}/revise` | Changes the page by what the person asks in `ask`: a model writes the page again (P6-10, below). Answers the page as kept. |
| `DELETE /memory/pages/{id}` | Removes the page. |
| `PUT /memory/spaces/{name}` | Marks a group, which is a space of the store, sensitive (`"sensitive": true`) or normal again (P6-11, below). `store.can_label` in `GET /memory` says whether it is offered. |
| `POST /memory/import` | Brings in an export: a zip, sent as the request body. Answers how many pages were added, changed and the same, the spaces they went to, and each file skipped with the reason. |
| `GET /memory/export` | Every page of the store as a zip of Markdown files to save (P6-13, below). It answers `application/zip` with a name for the file, and 409 `no_pages` when the store has none. |

| Answer | When |
| --- | --- |
| 400 `bad_request` | No title; no words; an opening line that is a heading or a list; a title with no letter or digit; a body that is not text; no `space`; a body that is not a zip; an export with no Markdown page, or with a file outside its own folder. |
| 404 `not_found` | No such page. Another person's page is this too: the id is looked for in the caller's own store. |
| 409 `no_store` | The person has no knowledge store. |
| 409 `cannot_change` | The store writes its own pages. |
| 409 `taken` | A new page's title makes the path of a page already in that space. |
| 413 `too_large` | A title or a page past its limit; an export with more pages than the limit, or larger than a request may be. |
| 409 `no_model` | Revise only: no model that is local or trusted can take the call, or the prompt setting is empty. Nothing was sent. |
| 502 `revise_failed` | Revise only: the model call failed, or its answer was not a page, or the page it wrote could not be kept. 504 when it ran out of time. The page is as it was. |
| 503 `unavailable` | The store did not open or could not be reached. Nothing changed. |

## Telling Keystone what to change

Under a page that can be changed is one field, "Tell Keystone what to change". The person writes a sentence, such as that a neighbour now does Fridays too, and a model writes the page again with that change made. This is P6-10; decision [1034](decisions/1034-a-page-changed-by-asking-is-a-call-with-no-chat-and-always-sensitive.md) says what was weighed.

1. `memory.ReviseOptions.Ask` tidies the sentence and holds it to `knowledge.memory_revise_ask_max_chars`.
2. `memory.ReviseRequest` builds the call: the prompt of `knowledge.memory_revise_prompt` as the system text, and one message with the page as it is (its title, opening line and words, each under a mark) and the sentence. The model has no tools.
3. **The call has no chat behind it, and is always sensitive.** `routedAside` (`internal/turn/memoryrevise.go`) asks `routing.Plan` for a route of the kind `memory` with the sensitive mark set, whatever the page's space is labelled, and builds the chain as a sensitive one. So the call reaches only a model that is local or trusted (fixed rule 3), first or as a fallback. The order is the memory rule's model, the person's default chat model, the fallback chain, and then each model of the registry by name. With no such model the answer is `409 no_model` and nothing is sent.
4. The call is made as every model call of a turn is: a started entry and an end entry in the audit log under the request's id, a usage record of the kind `memory`, the monthly cap and the memory pass's reserve asked first.
5. `memory.Revised` reads the answer: a line that starts `TITLE:`, a line that starts `SUMMARY:`, and everything after a line that starts `BODY:`. A fence around the answer, words before the first mark, and marks in bold or small letters are passed over. A title or opening line the model left out stays as it was. An answer with no `BODY:` mark, or with no words, is refused and the page is left as it was.
6. The page is saved with `memory.ChangePage`, as a change typed by hand is, under the same limits. A page the model wrote too long, or with a list for an opening line, is not kept.

Nothing is kept of the sentence but its place in the audit log's entry for the call.

**Put it back.** After a rewrite the screen says what was altered, which of the title, the opening line and the words, with **Put it back** beside it. The screen held the page as it was before the call, and putting it back saves that through the page's own route, as a change typed by hand is saved. The offer lasts while the screen is open and until the page is changed again; the store keeps one copy of a page and no history (decision [1037](decisions/1037-a-rewrite-is-put-back-from-the-open-screen-and-the-store-keeps-no-history.md)). A rewrite that altered nothing says the page was kept as it was.

## Marking a group sensitive

Each group's head has **Mark sensitive**, or **Mark normal** on a group that is sensitive. A group's rows follow its label at once: one just marked sensitive hides them, one marked normal shows them, and marking forgets that the rows were asked for (`groupShown` in `memoryPages.ts`; until knowledge 019 the screen held this from the label it opened with). This is P6-11; decision [1035](decisions/1035-a-person-labels-their-own-groups-and-marking-takes-nothing-back.md) says what was weighed.

The store's side is a seventh capability, `SetLabel`, and one call, `SetLabel(ctx, space, label)`. The built-in store has it. Waymarks and `none` do not: a Waymarks space is labelled in Waymarks. The contract suite's `set label` check proves a store that claims it: a label that is neither is refused, a marked space is sensitive in a read, in the catalog and in a search, the catalog's marker moves once and not again for the same label, and marking it normal puts everything back.

- **Marking sensitive is done at once.** It only narrows: from the next read, what is in the group reaches only models marked local or trusted (fixed rule 3), in recall, in the map, and in a change asked for in words. The group's rows are then hidden on the screen until asked for.
- **Marking normal is asked about first**, and says what it gives up: the group's pages may then be given to any model the person uses, hosted ones included.
- **Marking takes nothing back.** A page a hosted model was given yesterday was given. A chat that was sent the group's content while it was sensitive stays held to local and trusted models.
- A group that holds facts the memory pass kept from a held chat is shown as sensitive whatever its label, as P6-07 built it.

The call is in the audit log as every API call is, and the server's log has one line for it with the request's id.

## An export

`memory.ReadExport` reads a zip of Markdown files. Each file is a page: between two opening lines of three hyphens, a `name` (or `title`) and a `description` (or `summary`), then its words. The description becomes the page's opening line. A file with nothing between hyphens is all body, and is named by its file.

A name that is a file's name, such as `dev-tooling`, is made a title: `Dev Tooling`. A word listed in `knowledge.memory_import_capitals` is written as it is listed, so `mcp-tools` is `MCP Tools`.

Where a file sits says where its page goes:

| In the export | Space | Kind |
| --- | --- | --- |
| At the top | `you` | `you` |
| `topics/`, `areas/`, `people/` | `topics`, `areas`, `people` | `topic`, `area`, `person` |
| `projects/<name>/` | `<name>` | `project` |
| `projects/<name>/areas/` and `people/` | `<name>`, at the path `areas/…` or `people/…` | `area`, `person` |
| Any other folder | The folder's name | none |

One folder around everything is taken as the export's own wrapping and dropped. A file that is no Markdown, has no words, is longer than `knowledge.memory_page_max_chars`, or lands where another did is skipped, and the answer names it with the reason. An export with more than `knowledge.memory_import_max_pages` pages, or with a file whose path climbs out of the export, is refused whole and nothing is written.

`memory.Import` writes each page with `WritePage`. A page already at the same space and path is replaced and keeps its id and the sources it cites, so bringing the same export in twice changes nothing, and bringing a newer one in changes only the pages that differ. A page the person removed comes back if the export still holds it.

**Labels.** A space the import makes is a normal one, as any new space is. A space that is already sensitive keeps its label, and its pages are held to it (fixed rule 3). The import marks nothing sensitive; the person does, a group at a time (below).

**No model is called**, and nothing leaves the machine: the export is read and written by code.

## The screens

`/memory` is the list. Each space is a group: a quiet name, then its pages as rows in one rounded card, each row a title, the opening line on at most two lines, and when it changed. You, Topics, Areas and People come first, in that order, then every other space by name; a group's pages come by title. What the memory pass kept from chats in a space is one more row of its group, "From your chats", which opens the facts with Correct and Forget. A sensitive group's rows are hidden until asked for. At the foot come two more groups. "How memory works" has three switches, each the person's own setting flipped where it is: Recall (`knowledge.recall`), Remember from chats (`knowledge.memory`) and Chat recaps (`chats.recap`), with their names and lines from the settings registry, and a row to the rest in Settings. A switch the person may not change is left out (decision 1036). "Every chat starts with" has the profile, and the map of the store folded shut.

A person with no knowledge store is told so in one card with **Turn on memory**, which sets their own `knowledge.adapter` to `built-in`, as Settings does; pages kept before come back with it. On a page, a new page or the facts from chats, the side menu still marks Memory and the top bar still says so.

With a store that takes pages, the head of the list has **Import**, which sends a zip the person picks and then says what came in and what was skipped, and **New page**.

`/memory/pages/{id}` is one page: a round way back, the title, a round bin, then the opening line, the group and when it changed, and the body. **Change this page** opens the three fields in place. The bin asks before it removes. At the foot of the screen, as a chat's composer is, **Tell Keystone what to change** takes one sentence; while a model writes, the screen says so, and then shows the page as kept.

`/memory/new` is a new page: its group (one of the four, a space there is, or a new name), title, opening line and words.

`/memory/from-chats/{space}` is the facts the memory pass kept in one space, as P6-07 built them.

The look follows the owner's reference of December 18, 2026, drawn from the design tokens: the list of groups, the rounded cards of rows, and the page with its round buttons.

## Writing the pages out

`memory.WriteExport` writes every page of a store as a zip of Markdown files in the shape `ReadExport` reads, so what Keystone writes Keystone reads back, and so does anything that reads the export it was modelled on. This is P6-13; decision [1038](decisions/1038-an-export-is-every-page-in-the-shape-the-import-reads-and-is-not-encrypted.md) has the choices.

1. Each page is one file: between two lines of three hyphens its `name` (the title), its `description` (the opening line) and its `kind`, then the rest of its words. The name and description are written in double quotation marks, so a colon or a quotation mark in a title comes back as it was.
2. `memory.FileOf` says where a page's file goes, as the table above read the other way: a page about the person at the top, `topics/`, `areas/` and `people/`, a project's pages under `projects/<name>/`, and any other space as a folder of its name.
3. One folder, `keystone-memory/`, is around everything. The import drops one such folder, so a store with only topics is not read back as pages about the person.
4. The import reads a `kind` when the file says one plain word for it. A page therefore comes back as the kind it was, wherever it sits. An export from elsewhere that says no kind is placed by its folders, as before.
5. A page whose space or path could not be read back to where it was, such as a space named `Topics` in capitals, is left out and counted. The route logs it, and the command prints that one was left out.

**Every space is written, the sensitive ones too.** The file goes to the person, not to a model, so fixed rule 3 has nothing to say about it. It is not encrypted, and the screen and the command say so.

**What is not written.** Facts the memory pass kept from chats that no page cites yet are sources, not pages. A space's label is not written either: a page brought into another install lands in a normal space, and the person marks it.

**Read back into the store it came from, nothing changes.** Read into an empty store, every page is at the same space and path with the same title, kind and words. Two things are not exact: a title that is all lower-case with hyphens, such as `dev-tooling`, is made a title again on the way in; and a first paragraph that ran over several lines comes back on one.

The route makes the whole zip before it sends the first byte, so a store that fails halfway answers with an error and not with half a file. The file is named `keystone-memory-<date>.zip`.

On the screen, **Export** sits between Import and New page when there is a page to write. It is a link the browser saves.

## The command

    go run ./tools/tenant pages check <export.zip>
    go run ./tools/tenant pages import <tenant-id> <export.zip>
    go run ./tools/tenant pages export <tenant-id> <new-file.zip>

`check` reads an export and prints each page's group, title, kind and file, and never a page's words. It opens no tenant. `import` does what the screen's Import does, for a tenant whose store takes pages; it opens that tenant, so on an install whose key is in a keychain it is the owner's to run or allow. `export` writes that tenant's pages to a new file, never over one that is there, with the file readable by its owner alone; it prints counts and no page's title or words, and it opens the tenant as `import` does.

## Settings

| Setting | Default | Who | Bounds |
| --- | --- | --- | --- |
| `knowledge.memory_page_max_chars` | 20000 | the install | The longest page written or brought in, opening line and words together. |
| `knowledge.memory_page_title_max_chars` | 120 | the install | The longest title. |
| `knowledge.memory_import_max_pages` | 500 | the install | The most pages in one export. |
| `knowledge.memory_import_capitals` | `AI API AWS CSS HTML iOS LLM MCP PR SQL UI URL` | the person | Words written their own way in a title made from a file's name. |
| `knowledge.memory_revise_prompt` | The three-mark instructions | the install | What the model is told when a page is changed by asking. Emptied, the box answers `409 no_model`. |
| `knowledge.memory_revise_max_output_tokens` | 4000 | the install | The longest page a model may write, 64 to 32000. |
| `knowledge.memory_revise_ask_max_chars` | 2000 | the install | The longest sentence a person may ask with, 20 to 20000. |
| `knowledge.memory_revise_timeout` | 2m | the install | How long the change may take, 5s to 30m. |

An export's size is bounded by `server.max_body_bytes`, as any request is.

## Checked by

- The contract suite, `write page`, for every store that claims `WritePage`.
- `go test ./internal/knowledge/memory`: an export's files are placed by their folders, titled and given their opening lines; an export that climbs out, holds no page or too many is refused, and a long page or a second file for one place is skipped; an export is brought in once however often it is sent, and a changed page keeps its id; a page of the person's own is written, changed and kept in bounds; the opening line of eleven bodies.
- `go test ./internal/turn`: an export is brought in over the route, listed by group with opening lines, and a page is read, changed, written and removed; eight bad calls are refused; another person's Memory screen lists none of it and their calls on the same id answer 404; with no store every call answers 409.
- `go test ./internal/knowledge/memory`, for the change by asking: seven answers are read by their marks, three that are no page leave the page as it was, and the request shows the page and the sentence.
- `go test ./internal/turn`, `TestAPageIsChangedBySayingWhatToChange`: on the test tenant a page is changed by one sentence, the call has its two audit entries and its usage record, a poem for an answer changes nothing, and an empty ask, a long one, a page that is not there and another person's page are refused. `TestAPageChangeGoesOnlyToALocalOrTrustedModel`: with only a hosted model that is not trusted nothing is sent and nothing is in the audit log; with a local model beside it the local one is asked, though the hosted one is the person's default.
- `go test ./internal/turn`, `TestAGroupIsMarkedSensitiveAndNormalAgain`: a group is marked and its pages read as sensitive, another person's group of the same name is untouched, it is marked normal again, and an export brought in again leaves a label as it is. The contract suite, `set label`, for every store that claims `SetLabel`.
- `go test ./internal/knowledge/memory`, for the export: a store of ten pages in eight spaces is written out, read back into itself with nothing changed and into an empty store with every page as it was; a store with one folder is not read back as pages about the person; fourteen places are written or refused; a title with a colon and quotation marks comes back; a call that is over, and a store that cannot be read, write nothing.
- `go test ./internal/turn`: the export route answers a zip that reads back, another person's holds none of it, and with no store it answers 409.
- `go test ./tools/tenant`, `TestPagesAreBroughtInAndWrittenOut`: the command brings an export in, writes it out to a new file only, prints no page's words, and what it wrote changes nothing when brought back.
- `web/app/test/memoryPages.test.ts`: the order and names of the groups, the words for when a page changed, what an import says, the routes, and that every class the screens use is styled from the tokens.

## Not here yet

- **Telling Keystone what to change across pages**, from the list: one sentence that finds its own page, or makes one. Today the box is on a page.
- **The rewrite's call through `aside.Run`.** Since P22-03 its route is chosen by `internal/aside` ([aside-calls.md](aside-calls.md)); the call itself is still made and recorded by the turn runner.
- **A folder of Markdown kept in step with the store**, the rest of the question in decision 0060. Today the store is written out as a zip when asked.
- **The export from the iPhone app.**
- **Pages in a Waymarks store** are read here and changed there.
