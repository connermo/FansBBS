-- Post labels describe the published content, independently of task planning.
INSERT INTO tag_groups(name,one_per_post) VALUES ('帖子类型',true),('话题',false) ON CONFLICT DO NOTHING;
INSERT INTO tags(name,description,group_id)
SELECT v.name,v.description,g.id FROM (VALUES
 ('分享','分享经历、成果或有价值的资源'),
 ('提问','提出问题，寻求解答和帮助'),
 ('讨论','交流观点，围绕一个话题展开讨论'),
 ('教程','提供步骤、方法和系统性的使用指南'),
 ('公告','发布社区通知、规则或重要安排')
) v(name,description) JOIN tag_groups g ON g.name='帖子类型'
ON CONFLICT DO NOTHING;
