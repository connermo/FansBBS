-- A chat may talk to another of the site's models than its agent's own.
ALTER TABLE agent_chats ADD COLUMN model_id bigint REFERENCES llm_models (id) ON DELETE SET NULL;
