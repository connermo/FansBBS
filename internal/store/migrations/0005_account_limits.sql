-- Mutes carry a reason, as suspensions do, and a suspension can end by
-- itself: suspended_until NULL while suspended means until lifted.
ALTER TABLE users ADD COLUMN mute_reason text NOT NULL DEFAULT '';
ALTER TABLE users ADD COLUMN suspended_until timestamptz;

-- When the user last changed their own username; changes are spaced out so
-- that a name cannot be passed around.
ALTER TABLE users ADD COLUMN username_changed_at timestamptz;
