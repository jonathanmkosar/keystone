# 0772. web.general_off is read at each search, names only general providers, and unread means none is tried

November 28, 2026 · decided in P7-09

## The question

The admin switches a general provider off for one person with the `tenant-admin` setting `web.general_off`: the names of general providers that person does not get. When is it read, what does a name that is not a general provider do, and what does a search do when the setting cannot be read?

## The decision

- **A string setting, names separated by commas**, in `settings/agents.json`, scope `tenant-admin`: only the admin sets it, for each person, and the person cannot (decision 0001). Spaces around names and repeated names are ignored.
- **Read at each search** from the person's own settings (`tenantsettings.Get`), so the admin's change counts from the next search with no restart.
- **Only general providers are switched off by it.** A name that is the admin's provider for this person, or no provider at all, changes nothing at search time. The admin's own call, `Install.SetGeneralOff`, refuses such a name, so the screens cannot store one; a name left by a provider later removed or made for one person does no harm.
- **Unread means no general provider is tried.** If the setting cannot be read, the search uses the person's own and the admin's for them, and the result has one line: the admin's general providers were not tried, since which of them are switched off could not be read. `web.Offered` returns an error rather than a list it cannot vouch for.
- **The web package reads the setting itself**, as the Google connectors read theirs, with the registry read once. The package enforces no fixed rule, and no guard imports it (checked by `fixed rules`).

## Why

- **Failing closed.** A provider the admin switched off for someone must never be tried for them; trying none of the general ones for one search is the smaller harm.
- **A setting, as the spec says**, so the admin's existing per-person settings screen and its audit already cover it.

## What it costs

- One read of the person's settings on each search, from their own database.
- A name the admin mistypes by hand in the settings screen is silently ignored; `SetGeneralOff`, which P7-08's screen uses, refuses it.
