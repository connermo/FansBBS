-- Groups of forums, each under its own heading in the forum list. A
-- sub-forum shows under its parent, whatever group it is given.
CREATE TABLE forum_groups (
    id         bigserial PRIMARY KEY,
    name       text NOT NULL,
    position   integer NOT NULL DEFAULT 0,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX forum_groups_name_key ON forum_groups (lower(name));

ALTER TABLE forums ADD COLUMN group_id bigint REFERENCES forum_groups (id) ON DELETE SET NULL;
