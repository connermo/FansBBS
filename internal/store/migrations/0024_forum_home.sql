-- A forum's rules and introduction, as Markdown its moderators write, for
-- its home page. The site's own is a setting.
ALTER TABLE forums ADD COLUMN about text NOT NULL DEFAULT '';

-- The site's replies of the last year, for its calendar.
CREATE INDEX comments_created_live_idx ON comments (created_at DESC) WHERE deleted_at IS NULL;
