-- Trust levels, 0 for a new account to 4. The server raises them as people
-- take part; administrators may set one by hand, which then stays.
ALTER TABLE users ADD COLUMN trust_level smallint NOT NULL DEFAULT 0 CHECK (trust_level BETWEEN 0 AND 4);
ALTER TABLE users ADD COLUMN trust_level_locked boolean NOT NULL DEFAULT false;
-- Those already here are past being new.
UPDATE users SET trust_level = 1;

-- Content waiting for a moderator: seen only by its author and the forum's
-- moderators, and nowhere else until approved.
ALTER TABLE posts ADD COLUMN pending_at timestamptz;
ALTER TABLE comments ADD COLUMN pending_at timestamptz;
CREATE INDEX posts_pending_idx ON posts (pending_at) WHERE pending_at IS NOT NULL AND deleted_at IS NULL;
CREATE INDEX comments_pending_idx ON comments (pending_at) WHERE pending_at IS NOT NULL AND deleted_at IS NULL;
