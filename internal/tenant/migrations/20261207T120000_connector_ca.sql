-- A connector's own certificate authority (decision 1025). ca is the PEM
-- text of the certificates an http connector's server is checked against,
-- in place of the computer's own list; '' means the computer's own list.
-- A certificate authority's certificate is public, so it is kept here and
-- not in the vault.
ALTER TABLE connectors ADD COLUMN ca TEXT NOT NULL DEFAULT '';
