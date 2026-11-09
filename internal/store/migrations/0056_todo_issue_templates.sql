-- Preserve legacy acceptance requirements in the issue description. Advancing
-- the version prevents an already-open older editor from silently replacing it.
UPDATE forum_todos SET body=CASE WHEN btrim(body)='' THEN '## 验收要求' || E'\n\n' || requirements ELSE body || E'\n\n## 验收要求\n\n' || requirements END,
 requirements='',version=version+1 WHERE btrim(requirements)<>'';
CREATE TABLE forum_todo_templates (
 forum_id bigint PRIMARY KEY REFERENCES forums(id),
 template text NOT NULL,
 version integer NOT NULL DEFAULT 1,
 updated_at timestamptz NOT NULL DEFAULT now()
);
