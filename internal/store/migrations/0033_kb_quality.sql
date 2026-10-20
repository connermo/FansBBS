-- Not every post belongs in the knowledge base. A post left out (too short,
-- or taken out by a moderator or by its forum) is still found by the site's
-- own search, by keywords, but agents searching the knowledge base do not
-- get it.
ALTER TABLE posts DROP CONSTRAINT posts_kb_status_check;
ALTER TABLE posts ADD CONSTRAINT posts_kb_status_check CHECK (kb_status IN ('pending', 'indexed', 'failed', 'excluded'));
ALTER TABLE posts ADD COLUMN kb_excluded boolean NOT NULL DEFAULT false;
ALTER TABLE forums ADD COLUMN kb_excluded boolean NOT NULL DEFAULT false;

-- Every post is looked at again under the new rule. Fragments that did not
-- change keep their embeddings.
INSERT INTO kb_jobs (post_id) SELECT id FROM posts WHERE deleted_at IS NULL ON CONFLICT (post_id) DO NOTHING;

-- A left-out post's fragments are kept apart, so that one being indexed
-- again does not show in the knowledge base meanwhile.
ALTER TABLE kb_chunks ADD COLUMN excluded boolean NOT NULL DEFAULT false;
