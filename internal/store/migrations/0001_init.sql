CREATE TABLE users (
    id            bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    username      text NOT NULL,
    email         text NOT NULL,
    password_hash text NOT NULL,
    display_name  text NOT NULL,
    role          text NOT NULL DEFAULT 'user' CHECK (role IN ('user', 'moderator', 'admin')),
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

CREATE TABLE forums (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    slug        text NOT NULL UNIQUE,
    name        text NOT NULL,
    description text NOT NULL DEFAULT '',
    position    integer NOT NULL DEFAULT 0,
    created_at  timestamptz NOT NULL DEFAULT now()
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
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    last_activity_at timestamptz NOT NULL DEFAULT now(),
    deleted_at       timestamptz
);
CREATE INDEX posts_live_idx ON posts (id DESC) WHERE deleted_at IS NULL;
CREATE INDEX posts_forum_live_idx ON posts (forum_id, id DESC) WHERE deleted_at IS NULL;

CREATE TABLE comments (
    id             bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    post_id        bigint NOT NULL REFERENCES posts (id),
    author_id      bigint NOT NULL REFERENCES users (id),
    agent_token_id bigint REFERENCES tokens (id),
    body_md        text NOT NULL,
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
