# Money

Folders: `internal/money` (the rows and the sums), `internal/money/simplefin` (the feed), `internal/moneyapi` (the routes, the background reads and the words a model is given). The turn's side is `internal/turn/money.go`. Decisions [1102](decisions/1102-money-is-a-part-of-keystone-and-only-reads.md) to [1105](decisions/1105-a-persons-money-is-read-by-a-model-on-their-own-machines.md).

What a person's accounts report: balances, transactions, categories, monthly budgets and payroll. It only reads. Nothing in it can pay, send or move money, and no feed is given a way to. The rows are the person's own database: `money_connections`, `money_calls`, `money_accounts`, `money_imports`, `money_rows`, `money_rules`, `money_budgets`, `money_payroll`. Amounts are whole cents.

## Where it comes from

- **SimpleFIN.** The person pays for it, connects their banks there, and pastes a setup token. It works once and is traded for a read-only address, kept in their vault as `money.simplefin.<id>` and in no log, error or answer. It is read every `money.read_every`, and at once by Refresh, up to `money.calls_a_day`. A read that fails keeps what was there, says why on the page, and is tried again after an hour. The first read asks for `money.first_days`, later ones for `money.days`.
- **A CSV file.** A bank's or a card's statement, a Venmo statement, or a payroll report. Its headings say which it is. It is looked at first and kept on a press, adding it twice adds nothing, and it can be taken back.

## What counts

`settle.go` works this out from every row whenever one changes, so a total does not depend on the order things came in.

1. A row that a file and a feed both report for one account is one row: the same cents, within three days, one for one. The person's category and note stay.
2. A move between the person's own accounts is in no total. One side's words must say it is a payment or a transfer.
3. A wallet's payment that a card or a bank paid for counts where the money left.
4. The person's word wins. `Transfer` leaves a row out, and any other category counts it again.
5. Payroll is shown and is in no total: the money that paid it left a bank account that is counted. An account in another currency, and an investment account until the person says so, are in no total.

A budget holds from the month it was set for onward. The day a card's payment is due is typed by the person: no feed gives it.

## In a chat

Decision 1105. A person with an account has the tool `read_money`, on a call whose every model is on their own machines, or on any with `money.hosted_models` on. The chat that has read it is held to such models from then on. On another call there is a line that says the money is there and cannot be read by this model. Payees and notes are other people's words, so what follows is reviewed as after any outside content. The model cannot change anything here.

## Routes

| Route | What |
| --- | --- |
| `GET /api/v1/money` | A month: in, spent, by category with budgets, wallets, payroll, and every account. |
| `GET /api/v1/money/rows` | The transactions, newest first, by month, account, category or words. |
| `PATCH /api/v1/money/rows/{row}` | A category or a note; `always` gives the payee the category from then on. |
| `PATCH`, `DELETE /api/v1/money/accounts/{account}` | Its name, kind, due day, and whether it counts; or removes it. |
| `POST /api/v1/money/connections`, `DELETE .../{connection}` | Connects SimpleFIN, or disconnects it and forgets its address. |
| `POST /api/v1/money/read` | Reads the feeds now. |
| `POST /api/v1/money/files`, `DELETE .../{file}` | Looks at or adds a file, or takes it back. |
| `PUT /api/v1/money/budgets` | What a category may cost each month from a month on. |
| `GET /api/v1/money/rules`, `DELETE .../{rule}` | The payees that always get a category. |

## Settings

`settings/money.json`: `money.read_every` (6h), `money.hosted_models` (off), `money.stale_after` (72h), `money.categories`, `money.first_days` (90), `money.days` (30), `money.calls_a_day` (20), `money.tick`, `money.read_timeout`, `money.file_max_bytes`.

## The screen

Money, a place of the side menu (`web/app/src/Money.tsx`, `MoneyAdd.tsx`, `/money`), and a card on the new chat screen (`MoneyCard.tsx`) for a person with an account, which goes when they hide Money from their menu. The view is `money` ([views.md](views.md)). It is provisional: there is no mockup.

## Not checked

No live SimpleFIN account has been read, and the readers of Venmo and payroll files were written without a real file. Plaid is not built.
