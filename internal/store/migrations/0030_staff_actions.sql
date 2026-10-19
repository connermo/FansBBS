-- What administrators and moderators do, for the record: who did what to
-- whom or what, with the values that changed. actor_id is null for what
-- the server does by a rule of its own.
CREATE TABLE staff_actions (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    actor_id    bigint REFERENCES users (id),
    action      text NOT NULL,
    target_kind text NOT NULL DEFAULT '',
    target_id   bigint,
    target      text NOT NULL DEFAULT '',
    details     jsonb,
    created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX staff_actions_actor_idx ON staff_actions (actor_id, id DESC);
CREATE INDEX staff_actions_target_idx ON staff_actions (target_kind, target_id, id DESC);
