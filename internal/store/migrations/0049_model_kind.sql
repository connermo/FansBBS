-- Image models share the provider/key registry but cannot run a chat agent.
ALTER TABLE llm_models ADD COLUMN kind text NOT NULL DEFAULT 'chat'
    CHECK (kind IN ('chat', 'image'));
