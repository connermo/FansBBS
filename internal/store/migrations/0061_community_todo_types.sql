-- Community work is organized around sustained deliverables.
-- Keep historical/custom labels already attached to tasks.
DELETE FROM todo_labels l USING todo_label_groups g
WHERE l.group_id=g.id AND g.name='待办类型'
 AND l.name IN ('Bug','需求','优化','文档','问题')
 AND NOT EXISTS (SELECT 1 FROM todo_tags tt WHERE tt.tag_id=l.id);

INSERT INTO todo_labels(name,description,group_id)
SELECT v.name,v.description,g.id FROM (VALUES
 ('产品研发','建设社区产品和技术能力，如功能开发、体验改进和系统重构'),
 ('内容建设','系统性积累和维护内容，如专题知识库、新人教程和帮助文档'),
 ('运营项目','持续推进社区参与和增长，如创作者计划、新人引导和系列活动'),
 ('社区治理','建立和改进社区规则及协作机制，如版规、举报流程和贡献者机制'),
 ('基础保障','保障社区持续稳定运行，如备份恢复、性能优化、监控和安全建设')
) v(name,description) JOIN todo_label_groups g ON g.name='待办类型'
ON CONFLICT DO NOTHING;
