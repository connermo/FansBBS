-- These are handling opinions, not classifications. Preserve old associations
-- as an explicitly marked migration record without changing task status.
INSERT INTO todo_activities(todo_id,actor_id,action,body)
SELECT t.id,t.creator_id,'opinion_migrated',
 '历史处理意见（由旧标签迁移，原标记者未记录）：' || string_agg(l.name,'、' ORDER BY l.name)
FROM forum_todos t JOIN todo_tags tt ON tt.todo_id=t.id JOIN todo_labels l ON l.id=tt.tag_id
WHERE l.name IN ('待补充','无效','暂不处理')
GROUP BY t.id,t.creator_id;
DELETE FROM todo_labels WHERE name IN ('待补充','无效','暂不处理');
DELETE FROM todo_label_groups g WHERE g.name='待办处理情况'
 AND NOT EXISTS (SELECT 1 FROM todo_labels l WHERE l.group_id=g.id);
