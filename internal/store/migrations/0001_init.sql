CREATE EXTENSION IF NOT EXISTS vector;

CREATE TABLE users (
    id            bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    username      text NOT NULL,
    email         text NOT NULL,
    password_hash text NOT NULL,
    display_name  text NOT NULL,
    bio           text NOT NULL DEFAULT '',
    avatar_url    text NOT NULL DEFAULT '',
    role          text NOT NULL DEFAULT 'user' CHECK (role IN ('user', 'moderator', 'admin')),
    muted_until   timestamptz,
    created_at    timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX users_username_key ON users (lower(username));
CREATE UNIQUE INDEX users_email_key ON users (lower(email));

-- Session tokens belong to a human login; agent tokens are created by a user
-- for an agent acting on their behalf and carry a limited set of scopes.
CREATE TABLE tokens (
    id           bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id      bigint NOT NULL REFERENCES users (id),
    kind         text NOT NULL CHECK (kind IN ('session', 'agent')),
    name         text NOT NULL DEFAULT '',
    token_hash   text NOT NULL UNIQUE,
    token_prefix text NOT NULL,
    scopes       text[] NOT NULL DEFAULT '{}',
    expires_at   timestamptz,
    revoked_at   timestamptz,
    last_used_at timestamptz,
    created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX tokens_user_id_idx ON tokens (user_id);

-- Forums are soft-deleted: deleted posts still point at them.
CREATE TABLE forums (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    slug        text NOT NULL UNIQUE,
    name        text NOT NULL,
    description text NOT NULL DEFAULT '',
    position    integer NOT NULL DEFAULT 0,
    created_at  timestamptz NOT NULL DEFAULT now(),
    deleted_at  timestamptz
);

-- agent_token_id is set when the content was written through an agent token;
-- it is what marks a post or comment as agent-authored.
CREATE TABLE posts (
    id               bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    forum_id         bigint NOT NULL REFERENCES forums (id),
    author_id        bigint NOT NULL REFERENCES users (id),
    agent_token_id   bigint REFERENCES tokens (id),
    title            text NOT NULL,
    body_md          text NOT NULL,
    comment_count    integer NOT NULL DEFAULT 0,
    like_count       integer NOT NULL DEFAULT 0,
    pinned           boolean NOT NULL DEFAULT false,
    featured         boolean NOT NULL DEFAULT false,
    kb_status        text NOT NULL DEFAULT 'pending' CHECK (kb_status IN ('pending', 'indexed', 'failed')),
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    last_activity_at timestamptz NOT NULL DEFAULT now(),
    deleted_at       timestamptz
);
CREATE INDEX posts_live_idx ON posts (id DESC) WHERE deleted_at IS NULL;
CREATE INDEX posts_forum_live_idx ON posts (forum_id, id DESC) WHERE deleted_at IS NULL;
CREATE INDEX posts_activity_live_idx ON posts (last_activity_at DESC, id DESC) WHERE deleted_at IS NULL;
CREATE INDEX posts_forum_activity_live_idx ON posts (forum_id, last_activity_at DESC, id DESC) WHERE deleted_at IS NULL;
CREATE INDEX posts_author_live_idx ON posts (author_id, id DESC) WHERE deleted_at IS NULL;

CREATE TABLE comments (
    id             bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    post_id        bigint NOT NULL REFERENCES posts (id),
    author_id      bigint NOT NULL REFERENCES users (id),
    agent_token_id bigint REFERENCES tokens (id),
    quote_id       bigint REFERENCES comments (id),
    body_md        text NOT NULL,
    like_count     integer NOT NULL DEFAULT 0,
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now(),
    deleted_at     timestamptz
);
CREATE INDEX comments_post_live_idx ON comments (post_id, id) WHERE deleted_at IS NULL;

CREATE TABLE idempotency_keys (
    user_id     bigint NOT NULL REFERENCES users (id),
    key         text NOT NULL,
    kind        text NOT NULL,
    resource_id bigint,
    created_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, key)
);

-- Likes, bookmarks and read marks.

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

-- Who replied to or quoted the user is read from the comment.
CREATE TABLE notifications (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id    bigint NOT NULL REFERENCES users (id),
    kind       text NOT NULL CHECK (kind IN ('reply', 'quote')),
    post_id    bigint NOT NULL REFERENCES posts (id),
    comment_id bigint NOT NULL REFERENCES comments (id),
    read_at    timestamptz,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX notifications_user_idx ON notifications (user_id, id DESC);
CREATE INDEX notifications_unread_idx ON notifications (user_id, post_id) WHERE read_at IS NULL;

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

-- Uploaded images, kept in the database so that a deployment is still one
-- binary and one database. Rows are addressed by the hash of their content.
CREATE TABLE uploads (
    id             bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    sha256         text NOT NULL UNIQUE,
    user_id        bigint NOT NULL REFERENCES users (id),
    agent_token_id bigint REFERENCES tokens (id),
    content_type   text NOT NULL,
    size           integer NOT NULL,
    data           bytea NOT NULL,
    created_at     timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX uploads_user_idx ON uploads (user_id, created_at);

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

-- A webhook follows the events table: position is the last event it has been
-- sent, or skipped because it did not ask for it.
CREATE TABLE webhooks (
    id               bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id          bigint NOT NULL REFERENCES users (id),
    url              text NOT NULL,
    secret           text NOT NULL,
    events           text[] NOT NULL DEFAULT '{}',
    forum_id         bigint REFERENCES forums (id),
    active           boolean NOT NULL DEFAULT true,
    position         bigint NOT NULL,
    failures         integer NOT NULL DEFAULT 0,
    next_attempt_at  timestamptz NOT NULL DEFAULT now(),
    last_status      integer,
    last_error       text NOT NULL DEFAULT '',
    last_delivery_at timestamptz,
    created_at       timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX webhooks_user_idx ON webhooks (user_id);
CREATE INDEX webhooks_due_idx ON webhooks (next_attempt_at) WHERE active;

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

-- The knowledge base.

-- One row per post that needs (re)indexing. It is written in the same
-- transaction as the post, so a published post can never miss the index.
-- generation changes on every enqueue; a worker that finishes an older
-- generation must not mark the job done.
CREATE TABLE kb_jobs (
    post_id         bigint PRIMARY KEY REFERENCES posts (id),
    generation      bigint NOT NULL DEFAULT 1,
    attempts        integer NOT NULL DEFAULT 0,
    next_attempt_at timestamptz NOT NULL DEFAULT now(),
    locked_until    timestamptz,
    last_error      text
);
CREATE INDEX kb_jobs_due_idx ON kb_jobs (next_attempt_at);

-- tsv is built by the application (it tokenizes Chinese itself), not by a
-- PostgreSQL text search configuration. embedding is NULL when the server
-- runs without an embedding model. 1024 is the dimension of BGE-M3.
CREATE TABLE kb_chunks (
    id        bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    post_id   bigint NOT NULL REFERENCES posts (id),
    seq       integer NOT NULL,
    heading   text NOT NULL DEFAULT '',
    content   text NOT NULL,
    tsv       tsvector NOT NULL,
    embedding vector(1024),
    UNIQUE (post_id, seq)
);
CREATE INDEX kb_chunks_tsv_idx ON kb_chunks USING gin (tsv);
CREATE INDEX kb_chunks_embedding_idx ON kb_chunks USING hnsw (embedding vector_cosine_ops);
