-- What a link on a line of its own in a post leads to, fetched by the
-- server and kept, so that pages show a card for it without asking the
-- other site anything. A cache: any row may be dropped and fetched again.
CREATE TABLE link_previews (
    id          bigserial PRIMARY KEY,
    url         text NOT NULL UNIQUE,
    status      text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'ok', 'failed')),
    -- page, github_repo, github_issue, github_pull, bilibili, youtube
    kind        text NOT NULL DEFAULT '',
    site_name   text NOT NULL DEFAULT '',
    title       text NOT NULL DEFAULT '',
    description text NOT NULL DEFAULT '',
    details     jsonb NOT NULL DEFAULT '{}',
    -- A small copy of the page's image, served from the site itself.
    image_type  text NOT NULL DEFAULT '',
    image       bytea,
    error       text NOT NULL DEFAULT '',
    failures    integer NOT NULL DEFAULT 0,
    fetched_at  timestamptz,
    -- When it is next fetched, if asked for; while one fetch runs, a little
    -- ahead, so that no other starts.
    refresh_at  timestamptz NOT NULL DEFAULT now(),
    created_at  timestamptz NOT NULL DEFAULT now()
);
