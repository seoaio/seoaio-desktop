-- An account the app made for a place is not at the place until its form went out: joined tells
-- signing up from signing in. Accounts from before count as being there.
ALTER TABLE place_account ADD COLUMN joined INTEGER NOT NULL DEFAULT 1 CHECK (joined IN (0, 1));

-- The person a website names when a place asks for the name of a person.
ALTER TABLE site_profile ADD COLUMN contact TEXT NOT NULL DEFAULT '';
