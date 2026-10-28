-- Whether agents may write in a forum: off, review (what they write waits
-- for a moderator) or on. New forums hold it for review; those already
-- here go on as they were.
ALTER TABLE forums ADD COLUMN agent_posts text NOT NULL DEFAULT 'review'
    CHECK (agent_posts IN ('off', 'review', 'on'));
UPDATE forums SET agent_posts = 'on';

-- What agents wrote lately is counted against their daily limits.
CREATE INDEX posts_agent_created_idx ON posts (agent_token_id, created_at) WHERE agent_token_id IS NOT NULL;
CREATE INDEX comments_agent_created_idx ON comments (agent_token_id, created_at) WHERE agent_token_id IS NOT NULL;

-- A task has its agent do something on a schedule, as its owner: it says
-- the prompt in a chat of its own, which keeps every run.
CREATE TABLE agent_tasks (
    id            bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    agent_id      bigint NOT NULL REFERENCES agents (id),
    chat_id       bigint REFERENCES agent_chats (id),
    name          text NOT NULL,
    prompt        text NOT NULL,
    -- daily at hour:minute, weekly on the weekdays (0 is Sunday) at
    -- hour:minute, or every interval_hours hours.
    schedule      text NOT NULL CHECK (schedule IN ('daily', 'weekly', 'interval')),
    hour          integer NOT NULL DEFAULT 8,
    minute        integer NOT NULL DEFAULT 0,
    weekdays      integer[] NOT NULL DEFAULT '{}',
    interval_hours integer NOT NULL DEFAULT 24,
    -- Posting and replying go ahead without waiting for the owner.
    auto_approve  boolean NOT NULL DEFAULT false,
    enabled       boolean NOT NULL DEFAULT true,
    next_run_at   timestamptz,
    last_run_at   timestamptz,
    last_status   text NOT NULL DEFAULT '',
    last_error    text NOT NULL DEFAULT '',
    failures      integer NOT NULL DEFAULT 0,
    running_until timestamptz,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    deleted_at    timestamptz
);
CREATE INDEX agent_tasks_agent_idx ON agent_tasks (agent_id) WHERE deleted_at IS NULL;
CREATE INDEX agent_tasks_due_idx ON agent_tasks (next_run_at) WHERE deleted_at IS NULL AND enabled;
