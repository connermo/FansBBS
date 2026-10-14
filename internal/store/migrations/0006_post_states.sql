-- What moderators can do to a post besides editing it.
--   closed:   no new replies. close_at closes it by itself at that time.
--   archived: frozen: no replies, edits or likes.
--   hidden:   out of every list, search and export; only its author and
--             moderators can open it.
--   locked:   the author can no longer edit or delete it.
-- A pin can end by itself at pinned_until, and pinned_globally puts the
-- post first in the list of all forums as well as its own.
ALTER TABLE posts ADD COLUMN closed_at timestamptz;
ALTER TABLE posts ADD COLUMN close_at timestamptz;
ALTER TABLE posts ADD COLUMN archived_at timestamptz;
ALTER TABLE posts ADD COLUMN hidden_at timestamptz;
ALTER TABLE posts ADD COLUMN locked_at timestamptz;
ALTER TABLE posts ADD COLUMN pinned_globally boolean NOT NULL DEFAULT false;
ALTER TABLE posts ADD COLUMN pinned_until timestamptz;
