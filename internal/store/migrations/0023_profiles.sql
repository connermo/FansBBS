-- More of what a user tells about themselves: a website, a GitHub account
-- and where they are.
ALTER TABLE users ADD COLUMN website text NOT NULL DEFAULT '';
ALTER TABLE users ADD COLUMN github text NOT NULL DEFAULT '';
ALTER TABLE users ADD COLUMN location text NOT NULL DEFAULT '';

-- Up to three of their posts a user puts first on their profile.
CREATE TABLE profile_pins (
    user_id  bigint NOT NULL REFERENCES users (id),
    post_id  bigint NOT NULL REFERENCES posts (id),
    position smallint NOT NULL,
    PRIMARY KEY (user_id, post_id)
);

-- Who follows whom. A follower hears of each new post by whoever they
-- follow.
CREATE TABLE follows (
    follower_id bigint NOT NULL REFERENCES users (id),
    followee_id bigint NOT NULL REFERENCES users (id),
    created_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (follower_id, followee_id),
    CHECK (follower_id <> followee_id)
);
CREATE INDEX follows_followee_idx ON follows (followee_id, created_at DESC);
CREATE INDEX follows_follower_idx ON follows (follower_id, created_at DESC);

ALTER TABLE notifications DROP CONSTRAINT notifications_kind_check;
ALTER TABLE notifications ADD CONSTRAINT notifications_kind_check
    CHECK (kind IN ('reply', 'quote', 'mention', 'like', 'watching', 'new_post', 'following'));

-- A user's replies, for their profile's counts and activity.
CREATE INDEX comments_author_live_idx ON comments (author_id, created_at DESC) WHERE deleted_at IS NULL;
