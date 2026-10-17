-- Replies to a reply are counted on it and listed under it.
CREATE INDEX comments_quote_idx ON comments (quote_id) WHERE quote_id IS NOT NULL;
