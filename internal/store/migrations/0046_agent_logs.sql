-- What each agent the site runs did, for its owner to look through: its
-- answers, the tools it called and its tasks' runs. What it did in other
-- people's chats is kept without what they said or asked for.
CREATE TABLE agent_logs (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    agent_id   bigint NOT NULL REFERENCES agents (id),
    ts         timestamptz NOT NULL DEFAULT now(),
    -- answer, tool or task
    kind       text NOT NULL,
    -- owner (its owner's chat), public (someone else's) or task
    source     text NOT NULL,
    chat_id    bigint,
    task_id    bigint,
    tool       text NOT NULL DEFAULT '',
    summary    text NOT NULL DEFAULT '',
    -- how it ended: ok, done, awaiting, error, declined, stopped, limit, and a task's statuses
    status     text NOT NULL DEFAULT '',
    error      text NOT NULL DEFAULT '',
    url        text NOT NULL DEFAULT '',
    attrs      jsonb NOT NULL DEFAULT '{}'
);
CREATE INDEX agent_logs_agent_idx ON agent_logs (agent_id, id DESC);
CREATE INDEX agent_logs_ts_idx ON agent_logs (ts);
