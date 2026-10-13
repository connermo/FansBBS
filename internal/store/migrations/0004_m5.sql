ALTER TABLE users ADD COLUMN avatar_url text NOT NULL DEFAULT '';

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
