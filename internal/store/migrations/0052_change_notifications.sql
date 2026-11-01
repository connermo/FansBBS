-- Notifications only wake workers. Durable events, delivery cursors and retries
-- remain in their existing tables. PostgreSQL delivers NOTIFY after commit.
CREATE FUNCTION fansbbs_notify_change() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    PERFORM pg_notify('fansbbs_changes', TG_ARGV[0]);
    RETURN NULL;
END;
$$;
CREATE TRIGGER events_notify_change AFTER INSERT ON events
    FOR EACH STATEMENT EXECUTE FUNCTION fansbbs_notify_change('events');
CREATE TRIGGER webhooks_notify_change AFTER INSERT OR DELETE OR UPDATE OF active, url, events, forum_id ON webhooks
    FOR EACH STATEMENT EXECUTE FUNCTION fansbbs_notify_change('webhooks');
