-- Backups taken through the site, for the record: the archive itself is
-- downloaded, not kept on the server.
CREATE TABLE backups (
    id             bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id        bigint NOT NULL REFERENCES users (id),
    schema_version text NOT NULL,
    row_count      bigint NOT NULL,
    byte_count     bigint NOT NULL,
    created_at     timestamptz NOT NULL DEFAULT now()
);
