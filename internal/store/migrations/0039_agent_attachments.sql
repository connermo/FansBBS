-- What a person attaches to a message: text files, or long text pasted.
ALTER TABLE agent_messages ADD COLUMN attachments jsonb;
-- Set once a chat's title was written for it, by its model or by its owner,
-- in place of its first words.
ALTER TABLE agent_chats ADD COLUMN titled boolean NOT NULL DEFAULT false;
