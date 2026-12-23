-- The plan of the workspace as SEOAIO said last, so that the app knows it offline too. Only
-- paid plans may keep more than one account at the same place for the same website.
ALTER TABLE seoaio_account ADD COLUMN plan_code TEXT NOT NULL DEFAULT '';
ALTER TABLE seoaio_account ADD COLUMN plan_name TEXT NOT NULL DEFAULT '';
ALTER TABLE seoaio_account ADD COLUMN plan_paid INTEGER NOT NULL DEFAULT 0 CHECK (plan_paid IN (0, 1));

-- Accounts the person made at places of the catalog, or at places of their own, for one website
-- on SEOAIO. The password is in the keychain under the id of the account, never here.
CREATE TABLE place_account (
    id           TEXT PRIMARY KEY,
    site_id      TEXT NOT NULL,
    directory_id TEXT NOT NULL,
    login        TEXT NOT NULL,
    email        TEXT NOT NULL DEFAULT '',
    note         TEXT NOT NULL DEFAULT '',
    password_set INTEGER NOT NULL DEFAULT 0 CHECK (password_set IN (0, 1)),
    created_at   INTEGER NOT NULL,
    updated_at   INTEGER NOT NULL,
    UNIQUE (site_id, directory_id, login COLLATE NOCASE)
) STRICT;
