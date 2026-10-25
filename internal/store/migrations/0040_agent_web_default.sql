-- Agents go on the web unless their owner says otherwise: those made before
-- it could are given it too.
UPDATE agents SET tools = array_append(tools, 'web') WHERE NOT ('web' = ANY (tools)) AND deleted_at IS NULL;
ALTER TABLE agents ALTER COLUMN tools SET DEFAULT '{read,web}';
