-- Money (phase 30, decision 1102): what a person's accounts report, kept
-- to be read. Nothing here can pay, send or move money.
--
-- Every amount is a whole number of cents, negative for money out. A day is
-- YYYY-MM-DD.

-- A feed the person connected. The address it is read at is a secret, in
-- the vault under money.<kind>.<id>.
CREATE TABLE money_connections (
    id          TEXT PRIMARY KEY,
    kind        TEXT NOT NULL CHECK (kind IN ('simplefin')),
    name        TEXT NOT NULL,
    created_at  TEXT NOT NULL,
    tried_at    TEXT NOT NULL DEFAULT '',
    read_at     TEXT NOT NULL DEFAULT '',
    -- problem is why the last read failed, and says what the feed itself
    -- warned of when it answered. Both are for a person.
    problem     TEXT NOT NULL DEFAULT '',
    says        TEXT NOT NULL DEFAULT ''
) STRICT, WITHOUT ROWID;

-- Each call to a feed, so its daily limit is kept.
CREATE TABLE money_calls (
    seq           INTEGER PRIMARY KEY AUTOINCREMENT,
    connection_id TEXT NOT NULL,
    at            TEXT NOT NULL
) STRICT;

CREATE INDEX money_calls_by_connection ON money_calls(connection_id, at);

-- connection_id is empty for an account made for a file, and for one whose
-- connection was removed. counted is whether
-- its rows are in the month's totals. due_day is the day of the month a
-- card's payment is due, which no feed says: the person gives it, 0 for
-- none. seen_at is when anything last reported the account.
CREATE TABLE money_accounts (
    id              TEXT PRIMARY KEY,
    connection_id   TEXT NOT NULL DEFAULT '',
    remote_id       TEXT NOT NULL DEFAULT '',
    org             TEXT NOT NULL DEFAULT '',
    name            TEXT NOT NULL,
    named_by_person INTEGER NOT NULL DEFAULT 0,
    kind            TEXT NOT NULL CHECK (kind IN ('bank', 'savings', 'card', 'wallet', 'loan', 'investment')),
    kind_by_person  INTEGER NOT NULL DEFAULT 0,
    currency        TEXT NOT NULL DEFAULT 'USD',
    balance_cents   INTEGER,
    available_cents INTEGER,
    balance_at      TEXT NOT NULL DEFAULT '',
    due_day         INTEGER NOT NULL DEFAULT 0,
    counted         INTEGER NOT NULL DEFAULT 1,
    seen_at         TEXT NOT NULL,
    created_at      TEXT NOT NULL
) STRICT, WITHOUT ROWID;

CREATE UNIQUE INDEX money_accounts_remote ON money_accounts(remote_id) WHERE remote_id <> '';

-- A file the person gave: taking it back removes what it brought.
CREATE TABLE money_imports (
    id         TEXT PRIMARY KEY,
    kind       TEXT NOT NULL CHECK (kind IN ('statement', 'venmo', 'payroll')),
    name       TEXT NOT NULL,
    account_id TEXT NOT NULL DEFAULT '',
    added      INTEGER NOT NULL,
    known      INTEGER NOT NULL,
    at         TEXT NOT NULL
) STRICT, WITHOUT ROWID;

-- source is the connection's id, or file. moved says the source itself
-- called the row a move between the person's own accounts. funding is what
-- paid for a wallet's payment, when the wallet says. category_by is person,
-- rule or empty. counts_as and with_id are worked out by Settle: transfer
-- for a move between accounts, same for one that another account's row
-- already counts, and the other row's id.
CREATE TABLE money_rows (
    id          TEXT PRIMARY KEY,
    account_id  TEXT NOT NULL REFERENCES money_accounts(id) ON DELETE CASCADE,
    source      TEXT NOT NULL,
    remote_id   TEXT NOT NULL,
    import_id   TEXT NOT NULL DEFAULT '',
    day         TEXT NOT NULL,
    cents       INTEGER NOT NULL,
    payee       TEXT NOT NULL,
    memo        TEXT NOT NULL DEFAULT '',
    funding     TEXT NOT NULL DEFAULT '',
    moved       INTEGER NOT NULL DEFAULT 0,
    category    TEXT NOT NULL DEFAULT '',
    category_by TEXT NOT NULL DEFAULT '' CHECK (category_by IN ('', 'rule', 'person')),
    note        TEXT NOT NULL DEFAULT '',
    counts_as   TEXT NOT NULL DEFAULT '' CHECK (counts_as IN ('', 'transfer', 'same')),
    with_id     TEXT NOT NULL DEFAULT '',
    created_at  TEXT NOT NULL
) STRICT, WITHOUT ROWID;

CREATE UNIQUE INDEX money_rows_remote ON money_rows(account_id, source, remote_id);
CREATE INDEX money_rows_by_day ON money_rows(day, id);

-- words is what a payee must hold, as Plain writes it, for its category.
CREATE TABLE money_rules (
    words      TEXT PRIMARY KEY,
    category   TEXT NOT NULL,
    created_at TEXT NOT NULL
) STRICT, WITHOUT ROWID;

-- What a category may cost in a month, from that month (YYYY-MM) on, until
-- a later row: changing it leaves the months before as they were. 0 is none.
CREATE TABLE money_budgets (
    category   TEXT NOT NULL,
    from_month TEXT NOT NULL,
    cents      INTEGER NOT NULL,
    PRIMARY KEY (category, from_month)
) STRICT, WITHOUT ROWID;

-- One pay date of a payroll report, for one worker. It is shown by itself
-- and is in no total: the money that paid it is in the bank's rows.
CREATE TABLE money_payroll (
    id          TEXT PRIMARY KEY,
    import_id   TEXT NOT NULL REFERENCES money_imports(id) ON DELETE CASCADE,
    day         TEXT NOT NULL,
    worker      TEXT NOT NULL,
    gross_cents INTEGER,
    net_cents   INTEGER,
    tax_cents   INTEGER
) STRICT, WITHOUT ROWID;

CREATE UNIQUE INDEX money_payroll_once ON money_payroll(day, worker, ifnull(gross_cents, 0), ifnull(net_cents, 0));
