-- Scripts are immutable, tested artifacts scoped to one agent. task_id is an
-- association, not a foreign key: tasks can refer to scripts without an FK cycle.
CREATE TABLE agent_scripts (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 agent_id bigint NOT NULL REFERENCES agents(id),
 creator_id bigint NOT NULL REFERENCES users(id),
 task_id bigint NOT NULL DEFAULT 0,
 name text NOT NULL,
 description text NOT NULL DEFAULT '',
 code text NOT NULL,
 allowed_hosts text[] NOT NULL DEFAULT '{}',
 input jsonb NOT NULL DEFAULT '{}',
 prompt_hash text NOT NULL DEFAULT '',
 source_hash text NOT NULL,
 eligible boolean NOT NULL,
 validation jsonb NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX agent_scripts_agent_idx ON agent_scripts(agent_id,id DESC);
ALTER TABLE agent_tasks ADD COLUMN script_id bigint REFERENCES agent_scripts(id),
 ADD COLUMN script_state jsonb NOT NULL DEFAULT '{}',
 ADD COLUMN script_failures integer NOT NULL DEFAULT 0,
 ADD COLUMN script_error text NOT NULL DEFAULT '',
 ADD COLUMN script_last_failed_id bigint;
