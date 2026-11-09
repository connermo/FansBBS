-- Processing context is separate from invitations to collaborate.
INSERT INTO todo_label_groups(name,one_per_post) VALUES ('待办处理情况',false) ON CONFLICT DO NOTHING;
UPDATE todo_labels l SET group_id=dest.id
FROM todo_label_groups src,todo_label_groups dest
WHERE l.group_id=src.id AND src.name='待办协作' AND dest.name='待办处理情况'
 AND l.name IN ('待补充','重复','无效','暂不处理');
UPDATE todo_labels SET description='适合首次参与社区建设的协作任务'
WHERE name='适合新手' AND description='适合首次参与者的小任务';
