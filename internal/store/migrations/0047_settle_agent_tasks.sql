-- Tasks whose run waited on its owner stayed waiting once they had
-- answered it in the task's chat; those with nothing waiting there are done.
UPDATE agent_tasks t SET last_status = 'done'
 WHERE t.last_status = 'awaiting' AND t.chat_id IS NOT NULL
   AND COALESCE((SELECT m.status FROM agent_messages m WHERE m.chat_id = t.chat_id AND m.role = 'assistant'
                 ORDER BY m.id DESC LIMIT 1), '') <> 'awaiting';
