# 0773. The admin's providers keep one state for everyone, and count each person's searches beside it

November 28, 2026 · decided in P7-09

## The question

State is kept for each provider: the admin's in `data/admin/`, a general provider's shared by everyone who uses it (`SPEC-web-search.md`, "States"). The admin's Operations shows search use for each person by provider, and a person's shows their searches of every provider they use. What is kept, and where?

## The decision

- **One state for each of the admin's providers**, in `data/admin/search.db` (`search_states`), as P7-06 began: a general provider spent, cooling, failing or refused at one person's search is so for everyone's next search, and its soft tests run once for the install. A provider for one person has one state too, which only that person's searches change. What is left, and the monthly total, are the provider's (`search_counts`).
- **Each person's searches of the admin's providers** are counted beside it, by provider, person and calendar month, with their cost (`search_person_counts`, made when the file is opened). `Install.PersonCounts(ctx, month)` gives them to the admin's Operations; `web.Offered` gives each person only their own.
- **A person's own providers are counted only in their own database**, as before; the admin sees those as counts only through the screens P7-08 builds.

## Why

- **One key, one quota.** A general provider has one key and one quota, so its state is a fact about the provider, not about who searched.
- **Showing a person the provider's total would tell them how much others search.** Their own count tells them what they used.

## What it costs

- A second write for each search answered by one of the admin's providers, in `data/admin/search.db`.
- A person shown a general provider as out may not have used it at all this month. The state is shared, and that is what it means.
