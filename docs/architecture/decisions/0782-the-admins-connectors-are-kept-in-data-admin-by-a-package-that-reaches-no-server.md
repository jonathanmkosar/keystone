# 0782. The admin's connectors are kept in data/admin/ by a package that reaches no server

November 28, 2026 · decided in P7-10

## The question

The admin's connectors are kept in `data/admin/`, each with `for`, and their tokens in the install vault (the spec). The admin's screens must add, list and change them, but `adminview` and `adminapi` may not reach `internal/connectors` or `internal/mcp/` (decision 0655). How are they kept and checked?

## The decision

- **`internal/sharedconnectors`** keeps them, in `data/admin/connectors.db` (`admin_connectors` and `admin_connector_tools`), opened for each piece of work and made when the first is added, with each token in the install vault as `connector.<name>`. It imports no network package and no package of a person's content.
- **What it does not know is given to it** as `Hooks`: `Check` (a person's connector rules, `connectors.Check`, so the address and command rules are the same code, decisions 0310 and 0311), `Taken` (whether a person's own connector has the name) and `People` (who is a person). `internal/app` builds them from `connectors.Options` and hands them, with `ListShared` (reach it now) and `Standing`, to the admin's view.
- **No function returns a token** but `Token`, which only the connectors' session code calls. A view says `has_token`.
- Removing one removes its tools, its token and its counts.

## Why

- The admin side stays clean by construction: the imports the `admin isolation` check holds are unchanged, and nothing the admin's routes call can read a person's connectors except through `Taken`, which answers yes or no.
- One set of entry rules: an admin connector is checked exactly as a person's, so no address rule can drift.

## What it costs

- Function fields in place of an import, which a reader follows through `internal/app`.
- A third small database in `data/admin/`, beside `search.db` and `services.db`.