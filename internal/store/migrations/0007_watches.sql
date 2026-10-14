-- How closely a user follows a post or a forum.
--   watching: told of every new reply (and, for a forum, every new post).
--   normal:   told of replies to their own posts, quotes and mentions.
--   muted:    told of nothing, and never counted unread.
-- A post's own level overrides its forum's; without either it is normal.
CREATE TABLE post_watches (
    user_id bigint NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    post_id bigint NOT NULL REFERENCES posts (id) ON DELETE CASCADE,
    level   text NOT NULL CHECK (level IN ('watching', 'normal', 'muted')),
    PRIMARY KEY (user_id, post_id)
);
CREATE INDEX post_watches_post_idx ON post_watches (post_id) WHERE level = 'watching';

CREATE TABLE forum_watches (
    user_id  bigint NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    forum_id bigint NOT NULL REFERENCES forums (id) ON DELETE CASCADE,
    level    text NOT NULL CHECK (level IN ('watching', 'muted')),
    PRIMARY KEY (user_id, forum_id)
);
CREATE INDEX forum_watches_forum_idx ON forum_watches (forum_id) WHERE level = 'watching';

-- More kinds of notification. Not all are about a reply: a like on a post,
-- a mention in one or a new post in a watched forum point at the post alone.
-- actor_id is who caused it; older rows take it from the comment.
ALTER TABLE notifications DROP CONSTRAINT notifications_kind_check;
ALTER TABLE notifications ADD CONSTRAINT notifications_kind_check
    CHECK (kind IN ('reply', 'quote', 'mention', 'like', 'watching', 'new_post'));
ALTER TABLE notifications ALTER COLUMN comment_id DROP NOT NULL;
ALTER TABLE notifications ADD COLUMN actor_id bigint REFERENCES users (id);
CREATE INDEX notifications_comment_idx ON notifications (comment_id) WHERE comment_id IS NOT NULL;
-- A like or a mention notifies once, however often it is taken back and
-- given again, or the text is edited.
CREATE UNIQUE INDEX notifications_like_once ON notifications (user_id, actor_id, post_id, COALESCE(comment_id, 0)) WHERE kind = 'like';
CREATE UNIQUE INDEX notifications_mention_once ON notifications (user_id, post_id, COALESCE(comment_id, 0)) WHERE kind = 'mention';
