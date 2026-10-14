-- Which kinds of notification the user is also sent by mail.
ALTER TABLE users ADD COLUMN mail_kinds text[] NOT NULL DEFAULT '{reply,quote,mention}';

-- A notification is looked at for mail once, a while after it is made: if
-- it was read on the site by then, no mail is sent. Those made before this
-- migration are never mailed.
ALTER TABLE notifications ADD COLUMN mail_checked_at timestamptz;
UPDATE notifications SET mail_checked_at = now();
CREATE INDEX notifications_mail_idx ON notifications (created_at) WHERE mail_checked_at IS NULL;
