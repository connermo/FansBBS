-- Groups gather users so that forums can be opened to them, and so that a
-- private message can go to all of them.
CREATE TABLE groups (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name        text NOT NULL,
    description text NOT NULL DEFAULT '',
    created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX groups_name_key ON groups (lower(name));

CREATE TABLE group_members (
    group_id   bigint NOT NULL REFERENCES groups (id) ON DELETE CASCADE,
    user_id    bigint NOT NULL REFERENCES users (id),
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (group_id, user_id)
);
CREATE INDEX group_members_user_idx ON group_members (user_id);

-- What a forum lets people do: read, reply, or also post. everyone_access
-- is for all visitors, though those not signed in can at most read; a group
-- listed in forum_group_access gets its own level on top. 'none' with no
-- groups listed makes a forum only its moderators see.
ALTER TABLE forums ADD COLUMN everyone_access text NOT NULL DEFAULT 'post'
    CHECK (everyone_access IN ('none', 'read', 'reply', 'post'));

CREATE TABLE forum_group_access (
    forum_id bigint NOT NULL REFERENCES forums (id),
    group_id bigint NOT NULL REFERENCES groups (id) ON DELETE CASCADE,
    level    text NOT NULL CHECK (level IN ('read', 'reply', 'post')),
    PRIMARY KEY (forum_id, group_id)
);

CREATE FUNCTION access_rank(level text) RETURNS int LANGUAGE sql IMMUTABLE AS $$
    SELECT CASE level WHEN 'read' THEN 1 WHEN 'reply' THEN 2 WHEN 'post' THEN 3 ELSE 0 END
$$;

-- forum_access is what the viewer (0 for someone not signed in) may do in
-- each forum: 0 nothing, 1 read, 2 reply, 3 post, 4 moderate. Staff
-- moderate every forum, and moderators named for a forum it and its
-- sub-forums. A sub-forum is closed to whoever cannot read its parent.
CREATE FUNCTION forum_access(viewer bigint) RETURNS TABLE (forum_id bigint, rank int)
LANGUAGE sql STABLE AS $$
    WITH own AS (
        SELECT f.id, f.parent_id,
               CASE
                   WHEN EXISTS (SELECT 1 FROM users u WHERE u.id = viewer AND u.role IN ('moderator', 'admin')) THEN 4
                   WHEN EXISTS (SELECT 1 FROM forum_moderators m
                                WHERE m.user_id = viewer AND (m.forum_id = f.id OR m.forum_id = f.parent_id)) THEN 4
                   WHEN viewer = 0 THEN least(access_rank(f.everyone_access), 1)
                   ELSE greatest(access_rank(f.everyone_access), COALESCE((
                       SELECT max(access_rank(a.level)) FROM forum_group_access a
                       JOIN group_members g ON g.group_id = a.group_id AND g.user_id = viewer
                       WHERE a.forum_id = f.id), 0))
               END AS rank
        FROM forums f WHERE f.deleted_at IS NULL
    )
    SELECT o.id, CASE
                     WHEN o.rank = 4 OR o.parent_id IS NULL THEN o.rank
                     WHEN COALESCE((SELECT p.rank FROM own p WHERE p.id = o.parent_id), 0) >= 1 THEN o.rank
                     ELSE 0
                 END
    FROM own o
$$;
