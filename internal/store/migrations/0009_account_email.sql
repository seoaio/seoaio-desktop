-- The email of the person who let the app sign in, as SEOAIO said last. A website whose profile
-- has no email of its own offers this one, also when the app signs up at a place.
ALTER TABLE seoaio_account ADD COLUMN email TEXT NOT NULL DEFAULT '';
