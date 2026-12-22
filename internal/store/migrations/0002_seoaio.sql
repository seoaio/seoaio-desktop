-- The SEOAIO account this app signed in to, through the browser. The key itself is in the
-- keychain of the operating system, never here.
CREATE TABLE seoaio_account (
    id             INTEGER PRIMARY KEY CHECK (id = 1),
    server         TEXT NOT NULL,
    allow_local    INTEGER NOT NULL DEFAULT 0,
    workspace_id   TEXT NOT NULL,
    workspace_name TEXT NOT NULL,
    device         TEXT NOT NULL,
    signed_in_at   INTEGER NOT NULL
) STRICT;
