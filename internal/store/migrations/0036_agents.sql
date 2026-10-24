-- Agents the site runs: a model, a prompt and the forum's tools, made by a
-- user for themselves and, if they choose, for everyone to talk to.

-- Models an administrator offers, at any OpenAI-compatible service.
CREATE TABLE llm_models (
    id             bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name           text NOT NULL,
    base_url       text NOT NULL,
    model          text NOT NULL,
    api_key_enc    text NOT NULL DEFAULT '',
    key_hint       text NOT NULL DEFAULT '',
    context_window integer NOT NULL DEFAULT 65536,
    max_output     integer NOT NULL DEFAULT 4096,
    supports_tools boolean NOT NULL DEFAULT true,
    enabled        boolean NOT NULL DEFAULT true,
    sort           integer NOT NULL DEFAULT 0,
    created_at     timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE agents (
    id                 bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    owner_id           bigint NOT NULL REFERENCES users (id),
    -- What the agent writes on the forum is marked with this token, as for
    -- agents outside the site. Its secret is never given out.
    token_id           bigint NOT NULL REFERENCES tokens (id),
    name               text NOT NULL,
    avatar_emoji       text NOT NULL DEFAULT '',
    avatar_color       text NOT NULL DEFAULT '',
    description        text NOT NULL DEFAULT '',
    system_prompt      text NOT NULL DEFAULT '',
    starters           text[] NOT NULL DEFAULT '{}',
    -- A model of the site's, or one at the owner's own service.
    model_id           bigint REFERENCES llm_models (id),
    custom_base_url    text NOT NULL DEFAULT '',
    custom_model       text NOT NULL DEFAULT '',
    custom_key_enc     text NOT NULL DEFAULT '',
    custom_key_hint    text NOT NULL DEFAULT '',
    temperature        real,
    -- What it may do when its owner talks to it: read, write.
    tools              text[] NOT NULL DEFAULT '{read}',
    visibility         text NOT NULL DEFAULT 'private' CHECK (visibility IN ('private', 'public')),
    -- On the owner's own service: messages a day each other person may send.
    public_daily_limit integer NOT NULL DEFAULT 20,
    disabled_at        timestamptz,
    created_at         timestamptz NOT NULL DEFAULT now(),
    updated_at         timestamptz NOT NULL DEFAULT now(),
    deleted_at         timestamptz
);
CREATE INDEX agents_owner_idx ON agents (owner_id) WHERE deleted_at IS NULL;
CREATE INDEX agents_public_idx ON agents (updated_at DESC) WHERE visibility = 'public' AND deleted_at IS NULL;
CREATE UNIQUE INDEX agents_token_idx ON agents (token_id);

-- A conversation of one person with one agent. Only that person sees it.
CREATE TABLE agent_chats (
    id              bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    agent_id        bigint NOT NULL REFERENCES agents (id),
    user_id         bigint NOT NULL REFERENCES users (id),
    title           text NOT NULL DEFAULT '',
    created_at      timestamptz NOT NULL DEFAULT now(),
    last_message_at timestamptz NOT NULL DEFAULT now(),
    -- Set while the agent answers, by whichever instance runs it, so that
    -- only one answer is written at a time.
    running_since   timestamptz,
    deleted_at      timestamptz
);
CREATE INDEX agent_chats_user_idx ON agent_chats (user_id, last_message_at DESC) WHERE deleted_at IS NULL;
CREATE INDEX agent_chats_agent_idx ON agent_chats (agent_id, user_id) WHERE deleted_at IS NULL;

CREATE TABLE agent_messages (
    id                bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    chat_id           bigint NOT NULL REFERENCES agent_chats (id),
    role              text NOT NULL CHECK (role IN ('user', 'assistant', 'tool')),
    body_md           text NOT NULL DEFAULT '',
    reasoning         text NOT NULL DEFAULT '',
    tool_calls        jsonb,
    tool_call_id      text NOT NULL DEFAULT '',
    tool_name         text NOT NULL DEFAULT '',
    status            text NOT NULL DEFAULT 'done' CHECK (status IN ('done', 'streaming', 'awaiting', 'error', 'stopped')),
    error             text NOT NULL DEFAULT '',
    model             text NOT NULL DEFAULT '',
    prompt_tokens     integer NOT NULL DEFAULT 0,
    completion_tokens integer NOT NULL DEFAULT 0,
    created_at        timestamptz NOT NULL DEFAULT now(),
    updated_at        timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX agent_messages_chat_idx ON agent_messages (chat_id, id);

-- What each person used of the site's models, a day at a time; and, on an
-- owner's own service, how many messages others sent each of their agents.
CREATE TABLE llm_usage (
    user_id           bigint NOT NULL REFERENCES users (id),
    day               date NOT NULL,
    agent_id          bigint NOT NULL DEFAULT 0,
    requests          integer NOT NULL DEFAULT 0,
    prompt_tokens     bigint NOT NULL DEFAULT 0,
    completion_tokens bigint NOT NULL DEFAULT 0,
    PRIMARY KEY (user_id, day, agent_id)
);
