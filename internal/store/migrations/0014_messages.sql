-- Private messages: a conversation between users and groups, kept apart
-- from posts so that nothing public (lists, search, the event stream,
-- webhooks, exports) can reach it.
CREATE TABLE conversations (
    id              bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    title           text NOT NULL,
    created_by      bigint NOT NULL REFERENCES users (id),
    created_at      timestamptz NOT NULL DEFAULT now(),
    last_message_at timestamptz NOT NULL DEFAULT now()
);

-- Who takes part: users named, and every member of a group named, for as
-- long as they are in it.
CREATE TABLE conversation_users (
    conversation_id bigint NOT NULL REFERENCES conversations (id),
    user_id         bigint NOT NULL REFERENCES users (id),
    created_at      timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (conversation_id, user_id)
);
CREATE INDEX conversation_users_user_idx ON conversation_users (user_id);

CREATE TABLE conversation_groups (
    conversation_id bigint NOT NULL REFERENCES conversations (id),
    group_id        bigint NOT NULL REFERENCES groups (id) ON DELETE CASCADE,
    created_at      timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (conversation_id, group_id)
);
CREATE INDEX conversation_groups_group_idx ON conversation_groups (group_id);

CREATE TABLE messages (
    id              bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    conversation_id bigint NOT NULL REFERENCES conversations (id),
    author_id       bigint NOT NULL REFERENCES users (id),
    agent_token_id  bigint REFERENCES tokens (id),
    body_md         text NOT NULL,
    created_at      timestamptz NOT NULL DEFAULT now(),
    deleted_at      timestamptz
);
CREATE INDEX messages_conversation_idx ON messages (conversation_id, id);

-- How far each participant has read.
CREATE TABLE conversation_reads (
    conversation_id bigint NOT NULL REFERENCES conversations (id),
    user_id         bigint NOT NULL REFERENCES users (id),
    last_read_id    bigint NOT NULL,
    PRIMARY KEY (conversation_id, user_id)
);

-- Members may message their own groups; anyone may message a group that
-- takes messages from everyone, such as the moderators.
ALTER TABLE groups ADD COLUMN messageable boolean NOT NULL DEFAULT false;
