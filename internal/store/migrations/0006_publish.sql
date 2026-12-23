-- Accounts of the person at places that take posts through an API, one for each kind of place
-- and server. The key or password itself is in the keychain, under the id of the account.
CREATE TABLE publish_account (
    id         TEXT PRIMARY KEY,
    kind       TEXT NOT NULL,
    host       TEXT NOT NULL,
    name       TEXT NOT NULL,
    -- client names this app at the place, where the place wants that with the key: Discourse.
    client     TEXT NOT NULL DEFAULT '',
    -- targets are the blogs or publications of the account, as JSON, found when connecting.
    targets    TEXT NOT NULL DEFAULT '[]',
    created_at INTEGER NOT NULL,
    UNIQUE (kind, host)
) STRICT;

-- What happened to a post that went to a place through its API, one for each website, place
-- and post. It is written down before the post leaves, so that the person learns of a post
-- that may be there although the app was closed before the place answered.
CREATE TABLE publication (
    site_id      TEXT NOT NULL,
    directory_id TEXT NOT NULL,
    post_id      TEXT NOT NULL REFERENCES post (id) ON DELETE CASCADE,
    state        TEXT NOT NULL CHECK (state IN ('unsure', 'sent')),
    account      TEXT NOT NULL DEFAULT '',
    target       TEXT NOT NULL DEFAULT '',
    url          TEXT NOT NULL DEFAULT '',
    -- note is what the place gave only once, such as the code to change an anonymous page.
    note         TEXT NOT NULL DEFAULT '',
    -- expires is the day on which the place takes the page down; waiting, that a moderator
    -- has yet to let the post through.
    expires      TEXT NOT NULL DEFAULT '',
    waiting      INTEGER NOT NULL DEFAULT 0 CHECK (waiting IN (0, 1)),
    sent_at      INTEGER NOT NULL,
    PRIMARY KEY (site_id, directory_id, post_id)
) STRICT;
