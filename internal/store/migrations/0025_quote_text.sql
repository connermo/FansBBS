-- The part of the quoted comment a reply quotes, when only a part was
-- selected; NULL shows the start of the comment.
ALTER TABLE comments ADD COLUMN quote_text text;
