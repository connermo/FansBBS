-- Each reader has their own cursor, including administrators reading a
-- shared site-agent task chat. Existing history starts read at migration.
CREATE TABLE agent_chat_reads (
 chat_id bigint NOT NULL REFERENCES agent_chats(id) ON DELETE CASCADE,
 user_id bigint NOT NULL REFERENCES users(id),
 message_id bigint NOT NULL DEFAULT 0,
 PRIMARY KEY(chat_id,user_id)
);
INSERT INTO agent_chat_reads(chat_id,user_id,message_id)
 SELECT c.id,c.user_id,COALESCE(max(m.id),0) FROM agent_chats c LEFT JOIN agent_messages m ON m.chat_id=c.id GROUP BY c.id,c.user_id;
INSERT INTO agent_chat_reads(chat_id,user_id,message_id)
 SELECT c.id,u.id,COALESCE((SELECT max(m.id) FROM agent_messages m WHERE m.chat_id=c.id),0)
 FROM agent_chats c JOIN users owner ON owner.id=c.user_id AND owner.system CROSS JOIN users u WHERE u.role='admin'
 ON CONFLICT DO NOTHING;
CREATE INDEX agent_messages_unread_idx ON agent_messages(chat_id,id) WHERE role='assistant' AND status<>'streaming';
