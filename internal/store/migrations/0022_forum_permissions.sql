-- Who may do what in a forum, one action at a time: view it, reply, post,
-- and attach files of their own. Each row gives one action to one kind of
-- people: everyone (visitors not signed in included, though they can only
-- ever view), every signed-in user, those at a trust level or above, or a
-- group's members. Nobody listed for an action means nobody but the
-- forum's moderators and staff may do it.
CREATE TABLE forum_permissions (
    forum_id    bigint NOT NULL REFERENCES forums (id),
    action      text NOT NULL CHECK (action IN ('view', 'reply', 'post', 'upload')),
    subject     text NOT NULL CHECK (subject IN ('everyone', 'users', 'trust', 'group')),
    trust_level smallint CHECK (trust_level BETWEEN 0 AND 4),
    group_id    bigint REFERENCES groups (id) ON DELETE CASCADE,
    CHECK ((subject = 'trust') = (trust_level IS NOT NULL)),
    CHECK ((subject = 'group') = (group_id IS NOT NULL))
);
CREATE UNIQUE INDEX forum_permissions_key
    ON forum_permissions (forum_id, action, subject, COALESCE(trust_level, -1), COALESCE(group_id, 0));

-- The levels set before, one action each. Attaching files went with
-- replying.
INSERT INTO forum_permissions (forum_id, action, subject)
SELECT f.id, a.action, CASE a.action WHEN 'view' THEN 'everyone' ELSE 'users' END
FROM forums f
JOIN (VALUES ('view', 1), ('reply', 2), ('upload', 2), ('post', 3)) AS a (action, rank)
    ON a.rank <= access_rank(f.everyone_access);

INSERT INTO forum_permissions (forum_id, action, subject, group_id)
SELECT g.forum_id, a.action, 'group', g.group_id
FROM forum_group_access g
JOIN (VALUES ('view', 1), ('reply', 2), ('upload', 2), ('post', 3)) AS a (action, rank)
    ON a.rank <= access_rank(g.level)
ON CONFLICT DO NOTHING;

DROP FUNCTION forum_access(bigint);
DROP FUNCTION access_rank(text);
DROP TABLE forum_group_access;
ALTER TABLE forums DROP COLUMN everyone_access;

-- forum_permits is what the viewer (0 for someone not signed in) may do in
-- each forum. Staff moderate every forum, and moderators named for a forum
-- it and its sub-forums; moderating, one may do everything. Replying,
-- posting and attaching need viewing too, and a sub-forum is closed to
-- whoever cannot view its parent.
CREATE FUNCTION forum_permits(viewer bigint)
RETURNS TABLE (forum_id bigint, view boolean, reply boolean, post boolean, upload boolean, moderate boolean)
LANGUAGE sql STABLE AS $$
    WITH me AS (
        SELECT u.id, u.role, u.trust_level FROM users u WHERE u.id = viewer AND viewer <> 0
    ),
    granted AS (
        SELECT p.forum_id, p.action FROM forum_permissions p
        WHERE (p.subject = 'everyone' AND (p.action = 'view' OR EXISTS (SELECT 1 FROM me)))
           OR (p.subject = 'users' AND EXISTS (SELECT 1 FROM me))
           OR (p.subject = 'trust' AND EXISTS (SELECT 1 FROM me WHERE me.trust_level >= p.trust_level))
           OR (p.subject = 'group' AND p.group_id IN (SELECT m.group_id FROM group_members m WHERE m.user_id = viewer))
    ),
    own AS (
        SELECT f.id, f.parent_id,
               EXISTS (SELECT 1 FROM me WHERE me.role IN ('moderator', 'admin'))
                   OR EXISTS (SELECT 1 FROM forum_moderators m
                              WHERE m.user_id = viewer AND (m.forum_id = f.id OR m.forum_id = f.parent_id)) AS moderate,
               EXISTS (SELECT 1 FROM granted g WHERE g.forum_id = f.id AND g.action = 'view') AS view,
               EXISTS (SELECT 1 FROM granted g WHERE g.forum_id = f.id AND g.action = 'reply') AS reply,
               EXISTS (SELECT 1 FROM granted g WHERE g.forum_id = f.id AND g.action = 'post') AS post,
               EXISTS (SELECT 1 FROM granted g WHERE g.forum_id = f.id AND g.action = 'upload') AS upload
        FROM forums f WHERE f.deleted_at IS NULL
    ),
    seen AS (
        SELECT o.*, o.moderate OR (o.view AND (o.parent_id IS NULL OR EXISTS (
                   SELECT 1 FROM own p WHERE p.id = o.parent_id AND (p.view OR p.moderate)))) AS sees
        FROM own o
    )
    SELECT s.id, s.sees, s.moderate OR (s.sees AND s.reply), s.moderate OR (s.sees AND s.post),
           s.moderate OR (s.sees AND s.upload), s.moderate
    FROM seen s
$$;
