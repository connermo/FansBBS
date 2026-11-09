-- Todo labels have an independent catalogue and lifecycle.
CREATE TABLE todo_label_groups (
    id           bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name         text NOT NULL,
    one_per_post boolean NOT NULL DEFAULT false,
    created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX todo_label_groups_name_key ON todo_label_groups (lower(name));

CREATE TABLE todo_labels (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name        text NOT NULL,
    description text NOT NULL DEFAULT '',
    group_id    bigint REFERENCES todo_label_groups (id) ON DELETE SET NULL,
    created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX todo_labels_name_key ON todo_labels (lower(name));


-- Copy groups needed by existing tasks and the seeded todo catalogue.
INSERT INTO todo_label_groups(name,one_per_post)
SELECT DISTINCT g.name,g.one_per_post FROM tag_groups g
WHERE g.name IN ('待办类型','待办优先级','待办协作')
 OR EXISTS (SELECT 1 FROM tags t JOIN todo_tags tt ON tt.tag_id=t.id WHERE t.group_id=g.id);
INSERT INTO todo_labels(name,description,group_id)
SELECT t.name,t.description,ng.id FROM tags t
LEFT JOIN tag_groups g ON g.id=t.group_id
LEFT JOIN todo_label_groups ng ON lower(ng.name)=lower(g.name)
WHERE g.name IN ('待办类型','待办优先级','待办协作')
 OR EXISTS (SELECT 1 FROM todo_tags tt WHERE tt.tag_id=t.id);

ALTER TABLE todo_tags DROP CONSTRAINT todo_tags_tag_id_fkey;
CREATE TEMP TABLE migrated_todo_tags ON COMMIT DROP AS
 SELECT tt.todo_id,nt.id AS tag_id FROM todo_tags tt JOIN tags t ON t.id=tt.tag_id JOIN todo_labels nt ON lower(nt.name)=lower(t.name);
DELETE FROM todo_tags;
INSERT INTO todo_tags SELECT todo_id,tag_id FROM migrated_todo_tags;
ALTER TABLE todo_tags ADD CONSTRAINT todo_tags_tag_id_fkey FOREIGN KEY(tag_id) REFERENCES todo_labels(id) ON DELETE CASCADE;

-- Remove todo-only seeds from the post catalogue; retain labels used by posts.
DELETE FROM tags t USING tag_groups g WHERE t.group_id=g.id
 AND g.name IN ('待办类型','待办优先级','待办协作')
 AND NOT EXISTS (SELECT 1 FROM post_tags pt WHERE pt.tag_id=t.id);
DELETE FROM tag_groups g WHERE g.name IN ('待办类型','待办优先级','待办协作')
 AND NOT EXISTS (SELECT 1 FROM tags t WHERE t.group_id=g.id);

-- Ensure built-ins also exist when a post label previously occupied a seed name.
INSERT INTO todo_label_groups(name,one_per_post) VALUES ('待办类型',false),('待办优先级',true),('待办协作',false) ON CONFLICT DO NOTHING;
INSERT INTO todo_labels(name,description,group_id)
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
) v(name,description,group_name) JOIN todo_label_groups g ON lower(g.name)=lower(v.group_name)
ON CONFLICT DO NOTHING;
