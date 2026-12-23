-- The AI of SEOAIO also writes for a place from the profile of the website alone, without a post:
-- such a text has the empty post id. So the table no longer points to a post; a trigger still
-- takes the texts of a post away with it.
CREATE TABLE draft_new (
    site_id      TEXT NOT NULL,
    directory_id TEXT NOT NULL,
    post_id      TEXT NOT NULL,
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

INSERT INTO draft_new SELECT site_id, directory_id, post_id, task_id, state, title, body, format, characters, max_length, credits, problem, updated_at FROM draft;
DROP TABLE draft;
ALTER TABLE draft_new RENAME TO draft;

CREATE TRIGGER draft_of_post AFTER DELETE ON post BEGIN
    DELETE FROM draft WHERE post_id = old.id;
END;
