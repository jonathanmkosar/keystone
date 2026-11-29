-- Signed-in sites (P10-09): the sites a person lists for the agent's
-- browser to keep a sign-in for, each a main domain that covers every name
-- under it. domain is the site, sensitive says a chat that reads it is held
-- for sensitive content (fixed rule 3), and the times say when it was
-- added, last signed in through the sign-in view and last used by the
-- agent; empty is never. The cookies are not here: they are kept sealed in
-- the person's files folder, one file a site, named by the site's id.
-- internal/tools/browser owns these tables. See
-- docs/architecture/browser-use.md.
CREATE TABLE browser_sites (
    id           TEXT PRIMARY KEY,
    domain       TEXT NOT NULL UNIQUE,
    sensitive    INTEGER NOT NULL DEFAULT 0 CHECK (sensitive IN (0, 1)),
    added_at     TEXT NOT NULL,
    signed_in_at TEXT NOT NULL DEFAULT '',
    used_at      TEXT NOT NULL DEFAULT ''
) STRICT;

-- The turns a sensitive signed-in site held their chat in, beside the hold
-- itself in turn_recall: so the browser tells a chat held by a sensitive
-- site alone, where it still opens that site's pages, from one held by
-- anything else, where it is off. The rows go with their turn.
CREATE TABLE browser_site_holds (
    turn_id TEXT NOT NULL REFERENCES turns(id) ON DELETE CASCADE,
    chat_id TEXT NOT NULL,
    domain  TEXT NOT NULL,
    at      TEXT NOT NULL,
    PRIMARY KEY (turn_id, domain)
) STRICT;

CREATE INDEX browser_site_holds_by_chat ON browser_site_holds(chat_id);
