-- A long chat keeps its earlier part as a summary: the model is given the
-- summary in place of the messages up to summary_upto.
ALTER TABLE agent_chats ADD COLUMN summary text NOT NULL DEFAULT '';
ALTER TABLE agent_chats ADD COLUMN summary_upto bigint;
