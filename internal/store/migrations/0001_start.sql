-- Times are milliseconds since 1970 in UTC. Passwords are never stored here; they are in
-- the keychain of the operating system.

CREATE TABLE website (
    id           TEXT PRIMARY KEY,
    name         TEXT NOT NULL,
    url          TEXT NOT NULL,
    kind         TEXT NOT NULL CHECK (kind IN ('wordpress', 'other')),
    username     TEXT NOT NULL DEFAULT '',
    password_set INTEGER NOT NULL DEFAULT 0,
    post_url     TEXT NOT NULL DEFAULT '',
    allow_local  INTEGER NOT NULL DEFAULT 0,
    -- What directories ask for.
    short_text   TEXT NOT NULL DEFAULT '',
    long_text    TEXT NOT NULL DEFAULT '',
    category     TEXT NOT NULL DEFAULT '',
    email        TEXT NOT NULL DEFAULT '',
    phone        TEXT NOT NULL DEFAULT '',
    address      TEXT NOT NULL DEFAULT '',
    logo_path    TEXT NOT NULL DEFAULT '',
    created_at   INTEGER NOT NULL
) STRICT;

CREATE TABLE post (
    id         TEXT PRIMARY KEY,
    title      TEXT NOT NULL,
    body       TEXT NOT NULL,
    link       TEXT NOT NULL DEFAULT '',
    link_text  TEXT NOT NULL DEFAULT '',
    tags       TEXT NOT NULL DEFAULT '[]',
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL
) STRICT;

CREATE TABLE post_version (
    post_id    TEXT NOT NULL REFERENCES post (id) ON DELETE CASCADE,
    website_id TEXT NOT NULL REFERENCES website (id) ON DELETE CASCADE,
    intro      TEXT NOT NULL DEFAULT '',
    state      TEXT NOT NULL DEFAULT 'open' CHECK (state IN ('open', 'unsure', 'sent', 'placed')),
    remote_url TEXT NOT NULL DEFAULT '',
    sent_as    TEXT NOT NULL DEFAULT '',
    sent_at    INTEGER,
    PRIMARY KEY (post_id, website_id)
) STRICT;

CREATE TABLE thread (
    id         TEXT PRIMARY KEY,
    url        TEXT NOT NULL UNIQUE,
    title      TEXT NOT NULL,
    keyword    TEXT NOT NULL DEFAULT '',
    state      TEXT NOT NULL CHECK (state IN ('to_answer', 'answered', 'skipped')),
    reply      TEXT NOT NULL DEFAULT '',
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL
) STRICT;

CREATE TABLE own_directory (
    id         TEXT PRIMARY KEY,
    name       TEXT NOT NULL,
    url        TEXT NOT NULL UNIQUE,
    category   TEXT NOT NULL,
    country    TEXT NOT NULL,
    language   TEXT NOT NULL,
    price      TEXT NOT NULL CHECK (price IN ('free', 'paid', 'both', 'unknown')),
    note       TEXT NOT NULL DEFAULT '',
    created_at INTEGER NOT NULL
) STRICT;

-- directory_id is the id of a built-in entry or of an own_directory row.
CREATE TABLE directory_mark (
    website_id   TEXT NOT NULL REFERENCES website (id) ON DELETE CASCADE,
    directory_id TEXT NOT NULL,
    state        TEXT NOT NULL CHECK (state IN ('to_do', 'sent', 'approved', 'rejected')),
    day          TEXT NOT NULL DEFAULT '',
    note         TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (website_id, directory_id)
) STRICT;

CREATE TABLE link (
    id         TEXT PRIMARY KEY,
    source     TEXT NOT NULL,
    target     TEXT NOT NULL,
    note       TEXT NOT NULL DEFAULT '',
    anchor     TEXT NOT NULL DEFAULT '',
    state      TEXT NOT NULL DEFAULT 'waiting' CHECK (state IN ('waiting', 'dofollow', 'nofollow', 'lost')),
    misses     INTEGER NOT NULL DEFAULT 0,
    problem    TEXT NOT NULL DEFAULT '',
    checked_at INTEGER,
    lost_at    INTEGER,
    created_at INTEGER NOT NULL,
    UNIQUE (source, target)
) STRICT;

CREATE TABLE setting (
    key   TEXT PRIMARY KEY,
    value TEXT NOT NULL
) STRICT;
