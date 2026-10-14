-- A suspended account cannot log in, and its tokens stop working at once.
-- Its content stays.
ALTER TABLE users ADD COLUMN suspended_at timestamptz;
ALTER TABLE users ADD COLUMN suspend_reason text NOT NULL DEFAULT '';

-- Settings an administrator changes at run time, one row each.
CREATE TABLE site_settings (
    key   text PRIMARY KEY,
    value text NOT NULL
);

-- Links that let someone register when registration is otherwise closed.
-- Only a hash of the code is kept. max_uses 0 means no limit.
CREATE TABLE invites (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    code_hash   text NOT NULL UNIQUE,
    code_prefix text NOT NULL,
    created_by  bigint NOT NULL REFERENCES users (id),
    note        text NOT NULL DEFAULT '',
    max_uses    integer NOT NULL DEFAULT 1,
    uses        integer NOT NULL DEFAULT 0,
    expires_at  timestamptz,
    revoked_at  timestamptz,
    created_at  timestamptz NOT NULL DEFAULT now()
);
