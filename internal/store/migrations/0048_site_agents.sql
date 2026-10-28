-- Agents of the site's own, which no one person owns: they belong to an
-- account of the site's, which posts in their name, and administrators
-- look after them together. Each moderates the forums it is given.

-- The site's account, made when the first site agent is: it cannot sign
-- in (it has no password) and gets no mail (its address goes nowhere).
ALTER TABLE users ADD COLUMN system boolean NOT NULL DEFAULT false;
CREATE UNIQUE INDEX users_system_key ON users (system) WHERE system;


-- The forums a site agent moderates, and those under them.
ALTER TABLE agents ADD COLUMN forum_ids bigint[] NOT NULL DEFAULT '{}';
