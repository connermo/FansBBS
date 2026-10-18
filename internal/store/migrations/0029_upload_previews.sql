-- Smaller copies of uploaded images, made when first asked for, to show in
-- pages instead of the original. data is null when the original is small
-- enough to be shown as it is.
CREATE TABLE upload_previews (
    sha256       text NOT NULL,
    max_side     integer NOT NULL,
    content_type text NOT NULL DEFAULT '',
    data         bytea,
    created_at   timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (sha256, max_side)
);
