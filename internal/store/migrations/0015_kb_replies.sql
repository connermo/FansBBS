-- Replies of at least 200 characters go into the knowledge base with their
-- post, each in fragments of its own; shorter ones are mostly thanks and
-- agreement. text_hash is a digest of the text a fragment was embedded
-- from, so that reindexing a post reuses the embeddings of fragments that
-- did not change.
ALTER TABLE kb_chunks ADD COLUMN comment_id bigint REFERENCES comments (id);
ALTER TABLE kb_chunks ADD COLUMN text_hash text NOT NULL DEFAULT '';

-- Posts that already have long replies are indexed again to take them in.
INSERT INTO kb_jobs (post_id)
SELECT DISTINCT c.post_id FROM comments c JOIN posts p ON p.id = c.post_id
WHERE c.deleted_at IS NULL AND p.deleted_at IS NULL AND char_length(c.body_md) >= 200
ON CONFLICT (post_id) DO NOTHING;
