-- An agent's picture may be an uploaded image, as a user's may.
ALTER TABLE agents ADD COLUMN avatar_url text NOT NULL DEFAULT '';
