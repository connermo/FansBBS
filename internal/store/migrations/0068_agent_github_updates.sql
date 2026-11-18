ALTER TABLE agent_tasks ADD COLUMN github_updates jsonb;

CREATE TABLE agent_task_github_snapshots (
 task_id bigint NOT NULL REFERENCES agent_tasks(id) ON DELETE CASCADE,
 repository text NOT NULL,
 day date NOT NULL,
 observed_at timestamptz NOT NULL,
 full_name text NOT NULL,
 stars integer NOT NULL,
 archived boolean NOT NULL,
 PRIMARY KEY (task_id, repository, day)
);
