-- Posts use topic labels only. Remove unused content-type defaults.
-- Keep any labels already used by posts and move them into topics.
DELETE FROM tags t USING tag_groups g
WHERE t.group_id=g.id AND g.name='帖子类型'
 AND (t.name,t.description) IN (
 ('分享','分享经历、成果或有价值的资源'),
 ('提问','提出问题，寻求解答和帮助'),
 ('讨论','交流观点，围绕一个话题展开讨论'),
 ('教程','提供步骤、方法和系统性的使用指南'),
 ('公告','发布社区通知、规则或重要安排'))
 AND NOT EXISTS (SELECT 1 FROM post_tags pt WHERE pt.tag_id=t.id);
UPDATE tags t SET group_id=dest.id FROM tag_groups src,tag_groups dest
WHERE t.group_id=src.id AND src.name='帖子类型' AND dest.name='话题';
DELETE FROM tag_groups WHERE name='帖子类型';
