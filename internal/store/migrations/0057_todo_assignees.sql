CREATE TABLE forum_todo_assignees (
 todo_id bigint NOT NULL REFERENCES forum_todos(id) ON DELETE CASCADE,
 user_id bigint NOT NULL REFERENCES users(id),
 position integer NOT NULL,
 accepted boolean NOT NULL DEFAULT false,
 agent_id bigint REFERENCES agents(id),
 chat_id bigint REFERENCES agent_chats(id),
 PRIMARY KEY(todo_id,user_id)
);
CREATE INDEX forum_todo_assignees_user_idx ON forum_todo_assignees(user_id,todo_id DESC);
INSERT INTO forum_todo_assignees(todo_id,user_id,position,accepted,agent_id,chat_id)
SELECT t.id,t.assignee_id,0,
 t.status IN ('active','review','done') OR EXISTS(SELECT 1 FROM todo_activities a WHERE a.todo_id=t.id AND a.actor_id=t.assignee_id AND a.action IN ('accept','auto_accept')),
 t.agent_id,t.chat_id FROM forum_todos t;
