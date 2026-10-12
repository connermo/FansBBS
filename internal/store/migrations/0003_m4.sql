ALTER TABLE users
    ADD COLUMN bio text NOT NULL DEFAULT '',
    ADD COLUMN muted_until timestamptz;

-- Forums are soft-deleted: deleted posts still point at them.
ALTER TABLE forums ADD COLUMN deleted_at timestamptz;

ALTER TABLE posts
    ADD COLUMN pinned boolean NOT NULL DEFAULT false,
    ADD COLUMN featured boolean NOT NULL DEFAULT false,
    ADD COLUMN like_count integer NOT NULL DEFAULT 0;
CREATE INDEX posts_activity_live_idx ON posts (last_activity_at DESC, id DESC) WHERE deleted_at IS NULL;
CREATE INDEX posts_forum_activity_live_idx ON posts (forum_id, last_activity_at DESC, id DESC) WHERE deleted_at IS NULL;
CREATE INDEX posts_author_live_idx ON posts (author_id, id DESC) WHERE deleted_at IS NULL;

ALTER TABLE comments
    ADD COLUMN like_count integer NOT NULL DEFAULT 0,
    ADD COLUMN quote_id bigint REFERENCES comments (id);

CREATE TABLE post_likes (
    post_id    bigint NOT NULL REFERENCES posts (id),
    user_id    bigint NOT NULL REFERENCES users (id),
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (post_id, user_id)
);

CREATE TABLE comment_likes (
    comment_id bigint NOT NULL REFERENCES comments (id),
    user_id    bigint NOT NULL REFERENCES users (id),
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (comment_id, user_id)
);

-- id orders a user's bookmarks, newest first.
CREATE TABLE bookmarks (
    id         bigint GENERATED ALWAYS AS IDENTITY,
    user_id    bigint NOT NULL REFERENCES users (id),
    post_id    bigint NOT NULL REFERENCES posts (id),
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, post_id)
);
CREATE INDEX bookmarks_user_idx ON bookmarks (user_id, id DESC);

-- A post is unread for a user while its last activity is newer than both the
-- user's account and their read mark.
CREATE TABLE post_reads (
    user_id bigint NOT NULL REFERENCES users (id),
    post_id bigint NOT NULL REFERENCES posts (id),
    read_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, post_id)
);

CREATE TABLE reports (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    reporter_id bigint NOT NULL REFERENCES users (id),
    post_id     bigint REFERENCES posts (id),
    comment_id  bigint REFERENCES comments (id),
    reason      text NOT NULL,
    status      text NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'resolved', 'dismissed')),
    resolved_by bigint REFERENCES users (id),
    resolved_at timestamptz,
    created_at  timestamptz NOT NULL DEFAULT now(),
    CHECK ((post_id IS NULL) <> (comment_id IS NULL))
);
CREATE INDEX reports_status_idx ON reports (status, id DESC);

-- The event stream. created_at is taken at insert rather than at transaction
-- start, because readers hold back the newest rows until writers that began
-- earlier have had time to commit.
CREATE TABLE events (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    type       text NOT NULL,
    forum_id   bigint NOT NULL,
    post_id    bigint NOT NULL,
    comment_id bigint,
    created_at timestamptz NOT NULL DEFAULT clock_timestamp()
);

-- One row per call made with an agent token.
CREATE TABLE audit_log (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    token_id   bigint NOT NULL REFERENCES tokens (id),
    user_id    bigint NOT NULL REFERENCES users (id),
    action     text NOT NULL,
    status     integer NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX audit_log_token_idx ON audit_log (token_id, id DESC);
