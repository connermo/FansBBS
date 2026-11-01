ALTER TABLE agent_messages ADD COLUMN image_generated boolean NOT NULL DEFAULT false;

-- A stable client key prevents a lost response from billing a second image.
-- The model id is a historical snapshot: deleting a model keeps its results.
CREATE TABLE agent_image_jobs (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 chat_id bigint NOT NULL REFERENCES agent_chats(id) ON DELETE CASCADE,
 user_id bigint NOT NULL REFERENCES users(id),
 model_id bigint NOT NULL,
 model text NOT NULL,
 prompt text NOT NULL,
 request_key text NOT NULL,
 user_message_id bigint REFERENCES agent_messages(id) ON DELETE SET NULL,
 assistant_message_id bigint REFERENCES agent_messages(id) ON DELETE SET NULL,
 status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','done','error','stopped')),
 image_path text NOT NULL DEFAULT '',
 error text NOT NULL DEFAULT '',
 created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(chat_id,request_key)
);
CREATE INDEX agent_image_jobs_user_date_idx ON agent_image_jobs(user_id,created_at);
CREATE INDEX agent_image_jobs_pending_idx ON agent_image_jobs(created_at) WHERE status='pending';
