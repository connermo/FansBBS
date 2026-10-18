-- Where each account was registered from, to limit how many are made from
-- one address or network in a while.
ALTER TABLE users ADD COLUMN signup_ip inet;
CREATE INDEX users_signup_idx ON users (created_at) WHERE signup_ip IS NOT NULL;
