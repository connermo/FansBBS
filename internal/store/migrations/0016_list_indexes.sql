-- The hot sort walks this instead of sorting every post.
CREATE INDEX posts_hot_live_idx ON posts ((like_count * 3 + comment_count) DESC, id DESC) WHERE deleted_at IS NULL;

-- Pinned posts are listed apart from the rest; these are few.
CREATE INDEX posts_pinned_live_idx ON posts (id DESC) WHERE deleted_at IS NULL AND (pinned OR pinned_globally);

-- Lists of a period (the hot posts of the week) start from these.
CREATE INDEX posts_created_live_idx ON posts (created_at DESC) WHERE deleted_at IS NULL;
