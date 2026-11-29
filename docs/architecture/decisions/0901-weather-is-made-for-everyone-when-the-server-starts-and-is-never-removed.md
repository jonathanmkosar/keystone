# 0901. Weather is made for everyone when the server starts, and is switched off, never removed

November 29, 2026 · decided in P7-11

## The question

"A new install has it as a general connector, switched on. The admin can switch it off for everyone or for one person." When is it made, what of an install made before P7-11, and what if the admin removes it?

## The decision

- **When the server starts**, `app.SeedBuiltins` (one line in `cmd/keystone/serve.go`) makes `weather` for everyone, switched on, outside content, added by `keystone`, when the install has no admin connector of that name. An install that has one keeps it, switch and all; its stored tools are refreshed to this build's.
- **The owner's install gets it too**, on its first start with this build: it is new to weather.
- **Never removed.** `sharedconnectors.Set.Remove` refuses a built-in connector; the admin switches it off for everyone (its switch) or for one person (`connectors.general_off`). It takes no token, command or address.
- **No person's names are checked** when it is made: a person who already has an own connector named `weather` keeps it, and its tools keep their names, so the built-in one's are not offered beside them. A later own connector of that name is refused as reserved, as for any general connector.
- `app.Handler` does not make it, so the tests and checks that build a server choose whether they have it.

## Why

- **Made at start, not with the install**, so an install that existed before P7-11 gets it, and the code is one place.
- **Never removed, so making it at every start is making it once.** If it could be removed, the next start would bring it back, or a mark of "made once" would have to be kept; switching off says what the admin means and keeps its counts.

## What it costs

- An admin who wants no trace of weather sees it listed, switched off. It is never offered while off.
