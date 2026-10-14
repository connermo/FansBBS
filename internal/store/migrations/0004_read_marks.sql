-- A post the user asked to see again stays unread until they open it, even
-- under a read mark.
ALTER TABLE post_reads ADD COLUMN marked_unread boolean NOT NULL DEFAULT false;

-- "Mark all read" as a line in time: posts whose latest activity is no later
-- than read_before count as read. forum_id 0 is every forum. One row per
-- scope, however many posts it covers.
CREATE TABLE read_marks (
    user_id     bigint NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    forum_id    bigint NOT NULL,
    read_before timestamptz NOT NULL,
    PRIMARY KEY (user_id, forum_id)
);
