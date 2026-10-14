-- An imported post keeps the ID it had where it came from, so that
-- importing it again finds it instead of making a copy.
ALTER TABLE posts ADD COLUMN external_id text;
CREATE UNIQUE INDEX posts_external_id_key ON posts (external_id) WHERE external_id IS NOT NULL;
