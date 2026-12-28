-- A text for a place can also come from an AI tool on this computer: tool names it. It is empty
-- for the AI of SEOAIO and for the person's own post.
ALTER TABLE draft ADD COLUMN tool TEXT NOT NULL DEFAULT '';
