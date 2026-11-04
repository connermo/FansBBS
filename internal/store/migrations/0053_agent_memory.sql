CREATE TABLE agent_memories (
    agent_id bigint NOT NULL REFERENCES agents(id) ON DELETE CASCADE,
    user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    enabled boolean NOT NULL DEFAULT true,
    revision bigint NOT NULL DEFAULT 0,
    items jsonb NOT NULL DEFAULT '[]',
    PRIMARY KEY (agent_id, user_id)
);
