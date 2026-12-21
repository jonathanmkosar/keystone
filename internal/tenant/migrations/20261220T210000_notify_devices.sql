-- Notices on the phone (P22-04). See docs/architecture/notify.md.
-- internal/notify owns the three tables.

-- One row for each phone a person added in the Keystone app. token is the
-- device token Apple gave the app, and goes nowhere but to Apple's push
-- service; topic is the app's bundle id, which Apple's service is told
-- with each notice. environment is the push service the app was built
-- for: production (api.push.apple.com) or development
-- (api.sandbox.push.apple.com). address is the Keystone address the phone
-- added itself from. app_open and open_chat are what the app last said:
-- that it is at the front, and on which chat; seen_at is when it said so,
-- and the word holds for notify.open_for.
CREATE TABLE notify_devices (
    id           TEXT PRIMARY KEY CHECK (id <> ''),
    token        TEXT NOT NULL UNIQUE CHECK (token <> ''),
    platform     TEXT NOT NULL CHECK (platform IN ('ios')),
    environment  TEXT NOT NULL CHECK (environment IN ('production', 'development')),
    topic        TEXT NOT NULL CHECK (topic <> ''),
    name         TEXT NOT NULL DEFAULT '',
    address      TEXT NOT NULL DEFAULT '',
    app_open     INTEGER NOT NULL DEFAULT 0 CHECK (app_open IN (0, 1)),
    open_chat    TEXT NOT NULL DEFAULT '',
    created_at   TEXT NOT NULL,
    seen_at      TEXT NOT NULL,
    last_sent_at TEXT NOT NULL DEFAULT '',
    last_outcome TEXT NOT NULL DEFAULT ''
) STRICT;

-- When each chat last sent a notice, for notify.gap. It goes with its chat.
CREATE TABLE notify_chats (
    chat_id TEXT PRIMARY KEY REFERENCES chats(id) ON DELETE CASCADE,
    sent_at TEXT NOT NULL
) STRICT, WITHOUT ROWID;

-- A notice held for the end of quiet hours: one for each chat, of the last
-- kind that was held. It goes with its chat, and is sent, or dropped, when
-- the quiet hours end.
CREATE TABLE notify_held (
    chat_id TEXT PRIMARY KEY REFERENCES chats(id) ON DELETE CASCADE,
    kind    TEXT NOT NULL CHECK (kind IN ('approval', 'reply', 'job')),
    held_at TEXT NOT NULL
) STRICT, WITHOUT ROWID;
