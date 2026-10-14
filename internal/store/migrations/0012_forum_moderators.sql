-- Moderators named for a forum moderate it and its sub-forums. Users with
-- the moderator or admin role moderate every forum.
CREATE TABLE forum_moderators (
    forum_id   bigint NOT NULL REFERENCES forums (id),
    user_id    bigint NOT NULL REFERENCES users (id),
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (forum_id, user_id)
);
CREATE INDEX forum_moderators_user_idx ON forum_moderators (user_id);
