-- Posts that SEOAIO wrote for one place where a link is placed by hand, one for each website,
-- place and post. They are kept from the moment SEOAIO starts writing, so that what was paid
-- for is never lost, even when the app is closed before SEOAIO is done.
CREATE TABLE draft (
    site_id      TEXT NOT NULL,
    directory_id TEXT NOT NULL,
    post_id      TEXT NOT NULL REFERENCES post (id) ON DELETE CASCADE,
    task_id      TEXT NOT NULL,
    state        TEXT NOT NULL CHECK (state IN ('writing', 'done', 'failed')),
    title        TEXT NOT NULL DEFAULT '',
    body         TEXT NOT NULL DEFAULT '',
    format       TEXT NOT NULL CHECK (format IN ('plain', 'markdown', 'html')),
    characters   INTEGER NOT NULL DEFAULT 0,
    max_length   INTEGER NOT NULL DEFAULT 0,
    credits      INTEGER NOT NULL DEFAULT 0,
    problem      TEXT NOT NULL DEFAULT '',
    updated_at   INTEGER NOT NULL,
    PRIMARY KEY (site_id, directory_id, post_id)
) STRICT;
