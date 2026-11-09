CREATE TABLE todo_tags (
 todo_id bigint NOT NULL REFERENCES forum_todos(id) ON DELETE CASCADE,
 tag_id bigint NOT NULL REFERENCES tags(id) ON DELETE CASCADE,
 PRIMARY KEY(todo_id,tag_id)
);
CREATE INDEX todo_tags_tag_idx ON todo_tags(tag_id,todo_id);
