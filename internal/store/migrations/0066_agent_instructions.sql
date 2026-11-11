ALTER TABLE agent_chats ADD COLUMN stop_requested boolean NOT NULL DEFAULT false;
CREATE TABLE agent_instructions (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 chat_id bigint NOT NULL REFERENCES agent_chats(id) ON DELETE CASCADE,
 body text NOT NULL,
 attachments jsonb,
 interrupt boolean NOT NULL DEFAULT false,
 status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','received')),
 message_id bigint REFERENCES agent_messages(id) ON DELETE CASCADE,
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX agent_instructions_pending_idx ON agent_instructions(chat_id,id) WHERE status='pending';
