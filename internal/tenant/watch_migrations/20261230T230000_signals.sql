-- The signal inbox (P22-10): what came into a person's mail and calendar.
-- A message's own words are not kept: only its head and Gmail's snippet.
CREATE TABLE signal_sources (
    source      TEXT PRIMARY KEY CHECK (source IN ('gmail', 'calendar')),
    marker      TEXT NOT NULL DEFAULT '',  -- where the mailbox stood, or 'read' for a calendar read once
    asked_at    TEXT NOT NULL DEFAULT '',  -- when it last answered
    next_at     TEXT NOT NULL DEFAULT '',  -- when it is asked again
    fails       INTEGER NOT NULL DEFAULT 0,
    quiet       INTEGER NOT NULL DEFAULT 0, -- asks that brought nothing since the last line in the audit log
    quiet_since TEXT NOT NULL DEFAULT ''
) STRICT, WITHOUT ROWID;

CREATE TABLE signals (
    id       INTEGER PRIMARY KEY,
    source   TEXT NOT NULL CHECK (source IN ('gmail', 'calendar')),
    ref      TEXT NOT NULL,                -- the source's own id for this one thing
    kind     TEXT NOT NULL CHECK (kind IN ('mail_in', 'mail_out', 'event_new', 'event_changed', 'event_cancelled')),
    thread   TEXT NOT NULL DEFAULT '',     -- the mail's thread, or the event
    who      TEXT NOT NULL DEFAULT '',     -- who sent it or arranged it
    towards  TEXT NOT NULL DEFAULT '',     -- who a message went to
    subject  TEXT NOT NULL DEFAULT '',
    snippet  TEXT NOT NULL DEFAULT '',
    labels   TEXT NOT NULL DEFAULT '',
    bulk     INTEGER NOT NULL DEFAULT 0,
    at       TEXT NOT NULL,                -- when it was sent, or when the change was seen
    starts   TEXT NOT NULL DEFAULT '',     -- an event's start
    seen_at  TEXT NOT NULL,
    state    TEXT NOT NULL DEFAULT 'new' CHECK (state IN ('new', 'filed', 'brief', 'today', 'waiting', 'stuck')),
    line     TEXT NOT NULL DEFAULT '',     -- one line for the brief
    why      TEXT NOT NULL DEFAULT '',     -- what sorted it
    tries    INTEGER NOT NULL DEFAULT 0,
    next_try TEXT NOT NULL DEFAULT '',
    UNIQUE (source, ref)
) STRICT;
CREATE INDEX signals_by_state ON signals(state, at);
CREATE INDEX signals_by_thread ON signals(source, thread);

-- The calendar as it was last read, to tell what is new, moved or gone.
CREATE TABLE signal_events (
    calendar  TEXT NOT NULL,
    id        TEXT NOT NULL,
    title     TEXT NOT NULL,
    place     TEXT NOT NULL,
    starts_at TEXT NOT NULL,
    ends_at   TEXT NOT NULL,
    all_day   INTEGER NOT NULL,
    who       TEXT NOT NULL,
    PRIMARY KEY (calendar, id)
) STRICT, WITHOUT ROWID;
