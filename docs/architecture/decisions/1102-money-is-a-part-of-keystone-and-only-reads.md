# 1102: Money is a part of Keystone, and only reads

December 27, 2026.

## The question

The owner asked for a place that shows his spending from his cards, Venmo and payroll. It was first agreed as an app of its own beside Keystone, which would feed a card in it. Is it?

## The choice

**It is a part of Keystone with its own package, tables, routes, settings, page and view.** An app beside it would need its own sign-in, encryption, backup and updates, and a way to be trusted by Keystone, all of which Keystone has. Nothing else in Keystone imports `internal/money` but its routes and one file of the turn, so it can still be moved out.

**It only reads.** It has no way to pay or move money and is given none. Amounts are whole cents.

**One purchase counts once**, by the rules in `docs/architecture/money.md`. They are worked out again from every row after each change.

## What it costs

- Two purchases of the same amount in one account within three days, one only in a file and one only in a feed, are taken for one.
- A transfer whose words say nothing is counted as spending until the person marks it Transfer.
- The page is provisional: there is no mockup.
