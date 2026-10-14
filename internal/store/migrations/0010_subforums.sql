-- A forum can sit under another, one level deep. Its posts also show in
-- the parent's list, and what is set on the parent (read marks, watching)
-- reaches them too. A colour and an icon tell forums apart at a glance.
ALTER TABLE forums ADD COLUMN parent_id bigint REFERENCES forums (id);
ALTER TABLE forums ADD COLUMN color text NOT NULL DEFAULT '';
ALTER TABLE forums ADD COLUMN icon text NOT NULL DEFAULT '';
CREATE INDEX forums_parent_idx ON forums (parent_id) WHERE parent_id IS NOT NULL;
