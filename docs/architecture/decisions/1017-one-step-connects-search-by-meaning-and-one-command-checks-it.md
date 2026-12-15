# 1017. One step connects search by meaning, and one command checks it

December 3, 2026 · decided in the knowledge lane, on the owner's word that day

## The question

The engine on the home machine now serves an embedding model, `bge-m3`: 1024 numbers a vector, through the same gateway Keystone already calls for chat. The owner asked for the embedding work to be done, for a way to tell whether it is working on each side (the engine, Keystone, Waymarks), and for it to be built so a change of model later changes little.

Three things stood between the engine and a page found by meaning:

1. A registry entry in Keystone with the `embedding` capability.
2. Waymarks told which model and size it takes: its settings `search.embedding_model` and `search.vector_size`. Only an administrator of the instance may set them.
3. An embedder token in the person's vault, `knowledge.waymarks.embedder`: a Waymarks principal that may read pages and write their vectors. Only an administrator may make it.

Who does 2 and 3, and how is each side checked?

## The decision

**The one-step setup does 2 and 3, and one command checks all three sides.**

- **The setup** (`POST /api/v1/wiki-jobs/setup`, decision [1009](1009-the-waymarks-jobs-are-set-up-in-one-step.md)) already takes an administrator's Waymarks token once, uses it for that call and never keeps it. After the jobs, it now connects search by meaning (`setUpSearch` in `internal/wikijobs/setup.go`):
  1. It asks the person's embedding model for one vector of one invented sentence (`EmbeddingProbe` in `internal/turn/embeddings.go`, recorded and gated like any embedding call). The answer gives the name the vectors carry and their size. Nothing is typed by hand, so the size cannot be wrong.
  2. It sets Waymarks' two settings to that name and size.
  3. It makes the principal `keystone-embedder` with the grant `*:read,write_pages` where Waymarks has none, issues it a token, and keeps the token in the vault. The token is never sent back.
  With no embedding model it changes nothing and says so. A model that does not answer sets nothing up. A setup that failed on a job does not try. The reply carries `search`: the model, the size, what was said, any problem.
- **The screen offers it.** `GET /api/v1/wiki-jobs` carries `search` for a person whose store is Waymarks: whether the embedder's token is kept, and the name of the embedding model there is to connect (`searchState` in `internal/wikijobs/routes.go`, which calls no model and no Waymarks; `EmbeddingModel` in `internal/turn/embeddings.go`). The Wiki upkeep fold of the Scheduled screen shows Connect Waymarks while a job waits on its token or search by meaning waits on its own, says in a line how search by meaning stands, and lists what the setup said for it under the jobs.
- **The check**: `go run ./tools/tenant model check <tenant-id> <name>` (`tools/tenant/embedcheck.go`). Four lines: the entry; the engine (three invented sentences sent, the size and length of what came back, and whether two sentences that say one thing score above an unrelated one); the store (whether it takes vectors of this model, and how many pages wait for one); and the last refresh. It stores nothing and prints no key and no vector. It exits with an error when the engine side fails.
- **The entry** is ordinary: `bge-m3`, the Chat Completions adapter, the gateway's address, the key the chat models already use, the gateway's own certificate authority, class `local`.

## Why

- **The administrator's token stays the owner's.** He pastes it into Keystone himself, once. No tool and no agent reads it, and the embedder's token goes from Waymarks into the vault without being shown.
- **A change of model is the same step again.** Add the new entry, name it in `routing.embedding_model`, press Connect: Waymarks is told the new name and size, and the refresh makes new vectors because the old ones carry another model's name.
- **The size is measured.** The registry entry has no vector size, and a wrong one would make Waymarks refuse every vector. One call settles it.
- **A local model reads everything it is given.** `bge-m3` is class `local`, so fixed rule 3 lets it read sensitive pages. The grant `*` still covers normal spaces only: Waymarks never puts a sensitive space under `*`, and its owner adds one by name.

## What it costs

- The setup now makes one embedding call. For a hosted model that is a few cents at most, inside the embedding reserve.
- Setting Waymarks' model when it already held vectors of another leaves those unused until the refresh replaces them. The setup does not ask first.
- The check command sends its three sentences outside the audit log: it is the owner's tool on his own machine, and the sentences are invented.
- The embedder's grant leaves sensitive spaces without vectors until the owner adds them in Waymarks.

## What would change it

Waymarks refusing a model change while it holds vectors: the setup would then ask first. A second knowledge store that needs its own connection.
