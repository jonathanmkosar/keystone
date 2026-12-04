# 1018. Keystone asks Waymarks whether it knows its tokens, and the setup replaces a refused one

December 3, 2026 · decided in the knowledge lane, on the owner's word that day

## The question

On December 3, 2026 the token of one principal in the owner's Waymarks was revoked. Keystone's reader and intake secrets both held a token of that principal. For about seven hours every search, catalog read and page read a chat made was refused, and every source the memory pass added. Nothing on any screen said so: a chat carries on when its knowledge store is unavailable, the memory pass keeps its facts for later, and the line was only in the server's log (journal knowledge 011). The owner asked that it not fail quietly again.

How does Keystone find out, where does it say so, and what mends it?

## The decision

**Keystone asks Waymarks who each token it keeps is, says on the home screen and on Scheduled which ones Waymarks refused, and the one-step setup issues a new token for each.**

- **The question to Waymarks.** `GET /api/v1/knowledge/waymarks/tokens` (`Tokens` in `internal/wikijobs/tokens.go`). For each Waymarks token in the person's vault, the store's reader, intake and embedder and each wiki job's, Keystone calls `GET /v1/whoami` under it, all at once. The answer for each is `known`, `refused` (401, or 403 for a principal that may not call) or `unreachable` (anything else). The reply lists them by name, title and secret name, counts the refused, and says `unreachable` when none could be asked. No token is sent back. A store that is not Waymarks, or has no address, has none to ask about.
- **An answer stands for a while.** `knowledge.waymarks_token_check_every` (5 minutes): Waymarks writes a line in its audit log for every call, and a home screen is opened often. The setup forgets the answer, so the screen after it is true. At `0s` Waymarks is asked at every look.
- **The home screen says so** (`web/app/src/WaymarksNotice.tsx`, words in `waymarksTokens.ts`), drawn as the Operations notice beside it: "Waymarks no longer knows a token Keystone keeps", one line for each refused token saying what has stopped ("Keystone cannot read your wiki, so chats recall nothing from it."), and **Connect Waymarks again**, which goes to Scheduled with the setup open. When Waymarks did not answer at all it says the wiki cannot be reached, with nothing to connect.
- **Scheduled says so.** The Wiki upkeep fold's state reads "2 tokens refused" in the error colour, and open it has the same words beside **Connect Waymarks again**.
- **The setup mends it.** `POST /api/v1/wiki-jobs/setup` (decisions [1009](1009-the-waymarks-jobs-are-set-up-in-one-step.md) and [1017](1017-one-step-connects-search-by-meaning-and-one-command-checks-it.md)) used to leave any job with a token in the vault alone. It now asks Waymarks about that token first (`setUpOrKeep` in `setup.go`): a known one is left, a refused one is replaced, its principal kept or made and a new token issued and kept, and one Waymarks did not answer for is left with a line saying so. The same holds for the embedder.
- **The setup covers the reader and the intake.** Until now those two were stored by hand. The setup makes them when the vault has none or Waymarks refuses the one it has: `keystone-reader` with `*:read,search` and `keystone-intake` with `*:add_sources`, before the jobs, since nothing of Waymarks is read without the reader. The reply carries them as `roles`.
- **The command line says so.** `tenant model check` reads the store after listing the pages that need a vector, and says when it cannot be read: the list goes out under the embedder and looked well while the reader was refused.

## Why

- **Asking is the one way to know before a person is failed.** Keystone could have waited for a refused call and remembered it, but then the first sign is still a chat that recalled nothing, and the reader, the memory pass, the refresh and each job would each have to remember. One question that any token may ask, with no grant, covers all of them the same way.
- **`whoami` and not a real call.** It needs no action in the grant, so the intake's token, which reads nothing, is asked the same way as the reader's, and a refusal means the token and not the grant.
- **The home screen, because that is where the loss is.** Recall fails in a chat. A line only on Scheduled, or in Settings, is read by nobody who is not already looking for it.
- **The setup, because it already has what mending needs.** A refused token is mended by an administrator issuing another. The setup already takes an administrator's token once and never keeps it; making the person run Waymarks' command line would be the hand work decision 1009 took away.
- **A principal for each role.** Revoking a principal's token in Waymarks revokes every token of that principal. One principal behind the reader and the intake made one revoke stop both. With one each, and the least grant each needs, a revoke stops one thing and the reader cannot write.
- **Unreachable is not refused.** A Waymarks that is restarting must not be told to a person as a revoked token, and the setup must not issue new tokens because of a timeout.

## What was set aside

- **Remembering a refusal when it happens**, in recall, the memory pass, the refresh and the jobs. More places, and still after the fact. It would catch a revoke inside the five minutes; the question catches it at the next look.
- **A line in the chat's work box** when recall was refused. It would say it where it happened, and would say it in every reply until mended. The home notice says it once.
- **Asking at every look.** Seven lines in Waymarks' audit log each time the home screen opens.
- **Leaving the reader and intake to the command line.** Then the notice would name a fault the button beside it cannot mend.

## What follows

- A person whose Waymarks was connected before this has reader and intake tokens of whatever principal they were stored from. They are left while Waymarks knows them.
- A sensitive space is covered by none of the grants the setup gives: its owner adds it by name in Waymarks.
- The setup's `jobs` no longer says "It already has its token" for a token Waymarks refuses, so a second press is no longer always a no-op.

## Checked by

- `go test ./internal/wikijobs`: which tokens Waymarks refuses, with none sent back; the setup replacing the refused ones and leaving the known one; an answer standing for the interval, asked once for each token in three looks, and forgotten by the setup; no tokens for another store; an unreachable Waymarks told apart from a refusal; the setup making the reader and the intake with their grants.
- `go test ./tools/tenant`: the store line says a store that takes vectors cannot be read, and adds nothing for one that reads. The test uses a stand-in store in the process, since that folder may not use the network.
- `web/app/test/waymarksTokens.test.ts`: the notice's words, the fold's, the form's, and that the screens read the route.
- Seen in a browser against a stand-in Waymarks that refuses every token but one: the notice on the home screen with a line for each token, and the fold open on Scheduled with "5 tokens refused" and the form headed Connect Waymarks again.
