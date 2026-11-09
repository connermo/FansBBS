CREATE TABLE todo_settings (
 user_id bigint PRIMARY KEY REFERENCES users(id),
 auto_accept boolean NOT NULL DEFAULT false,
 agent_id bigint REFERENCES agents(id)
);
CREATE TABLE forum_todos (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 forum_id bigint NOT NULL REFERENCES forums(id),
 creator_id bigint NOT NULL REFERENCES users(id),
 assignee_id bigint NOT NULL REFERENCES users(id),
 title text NOT NULL,
 body text NOT NULL DEFAULT '',
 requirements text NOT NULL DEFAULT '',
 post_id bigint REFERENCES posts(id),
 due_at timestamptz,
 status text NOT NULL DEFAULT 'pending' CHECK(status IN ('pending','active','review','done','rejected','cancelled')),
 version integer NOT NULL DEFAULT 1,
 agent_id bigint REFERENCES agents(id),
 chat_id bigint REFERENCES agent_chats(id),
 created_at timestamptz NOT NULL DEFAULT now(),
 updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX forum_todos_forum_idx ON forum_todos(forum_id, id DESC);
CREATE INDEX forum_todos_assignee_idx ON forum_todos(assignee_id, id DESC);
CREATE TABLE todo_activities (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 todo_id bigint NOT NULL REFERENCES forum_todos(id),
 actor_id bigint NOT NULL REFERENCES users(id),
 action text NOT NULL,
 body text NOT NULL DEFAULT '',
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX todo_activities_todo_idx ON todo_activities(todo_id, id);
-- Durable notification outbox, including scheduled reminders. Deliveries and
-- chat messages commit atomically; a rollback leaves the item ready to retry.
CREATE TABLE todo_notices (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 todo_id bigint NOT NULL REFERENCES forum_todos(id),
 user_id bigint NOT NULL REFERENCES users(id),
 body text NOT NULL,
 deliver_at timestamptz NOT NULL DEFAULT now(),
 delivered_at timestamptz,
 read_at timestamptz,
 cancelled boolean NOT NULL DEFAULT false,
 reminder boolean NOT NULL DEFAULT false
);
CREATE INDEX todo_notices_due_idx ON todo_notices(deliver_at) WHERE delivered_at IS NULL AND NOT cancelled;
CREATE INDEX todo_notices_user_idx ON todo_notices(user_id,delivered_at DESC,id DESC);
