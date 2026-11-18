-- Keep task transcripts together while isolating each run's model context.
ALTER TABLE agent_chats ADD COLUMN task_context_start_id bigint;
