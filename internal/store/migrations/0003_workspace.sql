-- The app works for one website of the SEOAIO workspace at a time: posts, conversations, watched
-- links and the progress in directories belong to it through site_id, the id of the website on
-- SEOAIO. Rows from before signing in was required have site_id '' until the person moves them.

ALTER TABLE seoaio_account ADD COLUMN site_id TEXT NOT NULL DEFAULT '';

-- The websites of the workspace as SEOAIO listed them last, so that the app also works offline.
CREATE TABLE seoaio_site (
    id       TEXT PRIMARY KEY,
    name     TEXT NOT NULL,
    domain   TEXT NOT NULL,
    url      TEXT NOT NULL DEFAULT '',
    position INTEGER NOT NULL
) STRICT;

ALTER TABLE post ADD COLUMN site_id TEXT NOT NULL DEFAULT '';
CREATE INDEX post_site ON post (site_id, updated_at);

-- The same thread or link may matter for two websites.
CREATE TABLE thread_by_site (
    id         TEXT PRIMARY KEY,
    site_id    TEXT NOT NULL DEFAULT '',
    url        TEXT NOT NULL,
    title      TEXT NOT NULL,
    keyword    TEXT NOT NULL DEFAULT '',
    state      TEXT NOT NULL CHECK (state IN ('to_answer', 'answered', 'skipped')),
    reply      TEXT NOT NULL DEFAULT '',
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL,
    UNIQUE (site_id, url)
) STRICT;
INSERT INTO thread_by_site (id, url, title, keyword, state, reply, created_at, updated_at)
    SELECT id, url, title, keyword, state, reply, created_at, updated_at FROM thread;
DROP TABLE thread;
ALTER TABLE thread_by_site RENAME TO thread;

CREATE TABLE link_by_site (
    id         TEXT PRIMARY KEY,
    site_id    TEXT NOT NULL DEFAULT '',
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
    UNIQUE (site_id, source, target)
) STRICT;
INSERT INTO link_by_site (id, source, target, note, anchor, state, misses, problem, checked_at, lost_at, created_at)
    SELECT id, source, target, note, anchor, state, misses, problem, checked_at, lost_at, created_at FROM link;
DROP TABLE link;
ALTER TABLE link_by_site RENAME TO link;

-- What directories ask for, for one website on SEOAIO. The same columns on website are read only
-- to move them here.
CREATE TABLE site_profile (
    site_id    TEXT PRIMARY KEY,
    short_text TEXT NOT NULL DEFAULT '',
    long_text  TEXT NOT NULL DEFAULT '',
    category   TEXT NOT NULL DEFAULT '',
    email      TEXT NOT NULL DEFAULT '',
    phone      TEXT NOT NULL DEFAULT '',
    address    TEXT NOT NULL DEFAULT '',
    logo_path  TEXT NOT NULL DEFAULT ''
) STRICT;

-- How far a website on SEOAIO is in each directory. directory_mark keeps the marks of local
-- websites until they are moved here.
CREATE TABLE site_mark (
    site_id      TEXT NOT NULL,
    directory_id TEXT NOT NULL,
    state        TEXT NOT NULL CHECK (state IN ('to_do', 'sent', 'approved', 'rejected')),
    day          TEXT NOT NULL DEFAULT '',
    note         TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (site_id, directory_id)
) STRICT;
