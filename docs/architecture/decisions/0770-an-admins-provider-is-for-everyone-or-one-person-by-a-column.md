# 0770. One of the admin's providers is for everyone or for one person, by a column

November 28, 2026 · decided in P7-09

## The question

The spec gives each of the admin's search providers a `for`: `everyone`, or one person's id (`SPEC-web-search.md`, "Providers"). Where is it kept, what may it name, and what does an update that does not mention it do?

## The decision

- **A column of `data/admin/search.db`**, `for_whom`, `TEXT NOT NULL DEFAULT 'everyone'`, added when the file is opened if it is not there (`store_for.go`), as P7-07 added `trusted`. An install made before P7-09 reads every provider as for everyone, which is what each was. The entry's field is `Provider.For`, `for` in JSON.
- **Only the admin's providers carry it.** A person's database has no such column, and a person's own entry with a `for` is refused at Add and Update: it is theirs alone already.
- **What it may name.** Empty, at Add, is `everyone`. Any other value must be the id of a person of this install at the time it is set. Ids are made for each person and not reused, so a provider for someone who is later removed is offered to nobody.
- **An update with no `for` keeps the one stored.** Making a provider for one person general is done by naming `everyone`. An update that only switches a provider off, or changes its quota, can never make a provider for one person general by leaving the field out.
- **One name space still.** A provider for one person takes its name from the same space as every other provider, the person's own included (decision 0680), so a name in a result always means one provider.

## Why

- **The same shape as `trusted`**: one table for the admin's providers, one code path that reads both groups, and an old file that still opens.
- **Failing safe on update.** The admin's screens (P7-08) send partial entries; the only change that widens who gets a provider has to be said.

## What it costs

- The person's id is stored in `data/admin/`, beside the admin accounts. It is an id, not a name, and the admin already knows who each person is.
- A removed person's providers stay until the admin removes them; they are never searched.
