-- An account that was closed, by its owner or an administrator. Its posts
-- stay, but nothing ties them to the person any more: the name, address,
-- picture and password are wiped.
ALTER TABLE users ADD COLUMN anonymized_at timestamptz;
