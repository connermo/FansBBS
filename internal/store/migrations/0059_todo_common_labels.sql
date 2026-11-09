-- Seed the shared label catalogue without changing existing moderator labels.
INSERT INTO tag_groups(name,one_per_post) VALUES ('待办类型',false),('待办优先级',true),('待办协作',false) ON CONFLICT DO NOTHING;
INSERT INTO tags(name,description,group_id)
SELECT v.name,v.description,g.id FROM (VALUES
 ('Bug','缺陷：实际行为与预期不符','待办类型'),
 ('需求','新功能或能力扩展','待办类型'),
 ('优化','改进现有功能、性能或体验','待办类型'),
 ('文档','补充或改进文档','待办类型'),
 ('问题','需要解答或讨论的问题','待办类型'),
 ('P0','紧急：立即处理的严重故障或阻塞','待办优先级'),
 ('P1','高：优先安排的重要问题','待办优先级'),
 ('P2','正常：按计划处理','待办优先级'),
 ('P3','低：可延后处理','待办优先级'),
 ('需要帮助','欢迎协作或提供帮助','待办协作'),
 ('适合新手','适合首次参与者的小任务','待办协作'),
 ('待补充','需要更多信息才能继续','待办协作'),
 ('重复','已有其他待办跟踪同一事项','待办协作'),
 ('无效','不适用或无法确认的问题','待办协作'),
 ('暂不处理','目前不计划实施','待办协作')
) v(name,description,group_name) JOIN tag_groups g ON lower(g.name)=lower(v.group_name)
ON CONFLICT DO NOTHING;
