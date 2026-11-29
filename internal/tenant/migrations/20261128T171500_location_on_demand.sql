-- Location when the agent needs it (P10-08).
--
-- location_last is the person's last known position: one row, rounded, with
-- when it was read, replaced by each new reading (get_location's answer
-- from the page, or a position sent with a message) and removed once it is
-- older than location.keep_for. A run with no page uses it.
CREATE TABLE location_last (
    one       INTEGER PRIMARY KEY CHECK (one = 1),
    latitude  REAL NOT NULL CHECK (latitude BETWEEN -90 AND 90),
    longitude REAL NOT NULL CHECK (longitude BETWEEN -180 AND 180),
    decimals  INTEGER NOT NULL CHECK (decimals BETWEEN 1 AND 4),
    read_at   TEXT NOT NULL
) STRICT;

-- location_answers keeps each position get_location gave beside the turn
-- and the call it answered: where it came from (now, last known or home),
-- rounded. The rows go with the turn, and so with its chat. The memory pass
-- takes these positions out of a reply before it reads it.
CREATE TABLE location_answers (
    turn_id   TEXT NOT NULL REFERENCES turns(id) ON DELETE CASCADE,
    call_id   TEXT NOT NULL,
    source    TEXT NOT NULL CHECK (source IN ('now', 'last known', 'home')),
    latitude  REAL NOT NULL CHECK (latitude BETWEEN -90 AND 90),
    longitude REAL NOT NULL CHECK (longitude BETWEEN -180 AND 180),
    decimals  INTEGER NOT NULL CHECK (decimals BETWEEN 1 AND 4),
    read_at   TEXT NOT NULL DEFAULT '',
    at        TEXT NOT NULL,
    PRIMARY KEY (turn_id, call_id)
) STRICT;
