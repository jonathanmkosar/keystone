-- Signing in from the chat (P10-10): whether the agent's browser signs in
-- to a signed-in site by itself with the password the person saved for it
-- ('self', as shipped), or asks them first each time ('ask'). The password
-- is not here: it is in the person's vault, sealed, as site.<domain>.
-- internal/tools/browser owns this column. See
-- docs/architecture/browser-use.md.
ALTER TABLE browser_sites ADD COLUMN signin TEXT NOT NULL DEFAULT 'self' CHECK (signin IN ('self', 'ask'));
