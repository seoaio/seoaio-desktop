-- Directories of the person's own say how a link gets there, like the built-in ones: a
-- directory, a launch platform, a blog platform, a community, a forum or questions and answers.

ALTER TABLE own_directory ADD COLUMN kind TEXT NOT NULL DEFAULT 'directory'
    CHECK (kind IN ('directory', 'launch', 'blog', 'community', 'forum', 'qa'));
