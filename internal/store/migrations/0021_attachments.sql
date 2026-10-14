-- Files other than images, kept for download under their own names, and
-- files kept in object storage instead of here: data is then empty and the
-- server hands out a signed link to the object. A file sent straight to
-- object storage is recorded first and counts once completed.
ALTER TABLE uploads ALTER COLUMN data DROP NOT NULL;
ALTER TABLE uploads ADD COLUMN filename text NOT NULL DEFAULT '';
ALTER TABLE uploads ADD COLUMN storage text NOT NULL DEFAULT 'db' CHECK (storage IN ('db', 's3'));
ALTER TABLE uploads ADD COLUMN completed_at timestamptz DEFAULT now();
ALTER TABLE uploads ALTER COLUMN size TYPE bigint;
