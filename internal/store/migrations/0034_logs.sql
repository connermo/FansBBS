-- The site's log. Events (sign-ins, refusals, moderation, errors) are kept
-- half a year; requests, one row each, two weeks; the counts of requests
-- by minute and route, longer. Both big tables are split by day, so that
-- what is old goes as a whole partition; the server makes the partitions
-- of the coming days and drops those past keeping.

CREATE TABLE log_events (
    id           bigint GENERATED ALWAYS AS IDENTITY,
    ts           timestamptz NOT NULL,
    level        text NOT NULL,
    category     text NOT NULL,
    event        text NOT NULL,
    request_id   text NOT NULL DEFAULT '',
    user_id      bigint,
    username     text NOT NULL DEFAULT '',
    token_id     bigint,
    ip           inet,
    target_kind  text NOT NULL DEFAULT '',
    target_id    bigint,
    target_label text NOT NULL DEFAULT '',
    code         text NOT NULL DEFAULT '',
    message      text NOT NULL DEFAULT '',
    attrs        jsonb NOT NULL DEFAULT '{}',
    PRIMARY KEY (ts, id)
) PARTITION BY RANGE (ts);
CREATE INDEX log_events_event_idx ON log_events (event, ts DESC);
CREATE INDEX log_events_category_idx ON log_events (category, ts DESC);
CREATE INDEX log_events_ip_idx ON log_events (ip, ts DESC);
CREATE INDEX log_events_user_idx ON log_events (user_id, ts DESC) WHERE user_id IS NOT NULL;
CREATE INDEX log_events_request_idx ON log_events (request_id) WHERE request_id <> '';

CREATE TABLE log_requests (
    ts          timestamptz NOT NULL,
    request_id  text NOT NULL,
    ip          inet,
    forwarded   text NOT NULL DEFAULT '',
    user_agent  text NOT NULL DEFAULT '',
    method      text NOT NULL,
    route       text NOT NULL,
    operation   text NOT NULL DEFAULT '',
    path        text NOT NULL,
    status      integer NOT NULL,
    code        text NOT NULL DEFAULT '',
    bytes_in    bigint NOT NULL DEFAULT 0,
    bytes_out   bigint NOT NULL DEFAULT 0,
    dur_ms      integer NOT NULL,
    user_id     bigint,
    username    text NOT NULL DEFAULT '',
    token_id    bigint,
    agent       boolean NOT NULL DEFAULT false,
    cached      boolean NOT NULL DEFAULT false,
    PRIMARY KEY (ts, request_id)
) PARTITION BY RANGE (ts);
CREATE INDEX log_requests_id_idx ON log_requests (request_id);
CREATE INDEX log_requests_ip_idx ON log_requests (ip, ts DESC);
CREATE INDEX log_requests_route_idx ON log_requests (route, ts DESC);
CREATE INDEX log_requests_status_idx ON log_requests (status, ts DESC) WHERE status >= 400;
CREATE INDEX log_requests_user_idx ON log_requests (user_id, ts DESC) WHERE user_id IS NOT NULL;

-- Every request is counted here, also those not kept one by one. buckets
-- counts them by how long they took, by the bounds the server uses.
CREATE TABLE log_minutes (
    minute       timestamptz NOT NULL,
    method       text NOT NULL,
    route        text NOT NULL,
    status_class smallint NOT NULL,
    count        integer NOT NULL,
    dur_sum_ms   bigint NOT NULL,
    dur_max_ms   integer NOT NULL,
    buckets      integer[] NOT NULL,
    PRIMARY KEY (minute, method, route, status_class)
);
